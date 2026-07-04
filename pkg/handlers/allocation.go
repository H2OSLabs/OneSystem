package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/h2os/onesystem/pkg/models"
	"gorm.io/gorm"
)

// ---------- Create-time validation & capacity deduction ----------

// handleAllocationCreate performs Allocation-specific validation and capacity
// deduction inside a database transaction. It is called from CreateResource
// when kind == "Allocation".
//
// Flow:
//  1. Validate required spec fields (resource_ref, amount, pricing, lease).
//  2. Resolve referenced resource — must exist.
//  3. Determine initial phase (active or pending).
//  4. If phase == active, atomically deduct capacity.
//  5. Persist Allocation inside the same transaction.
//
// On success the Allocation resource is created and a 201 response is sent.
// On failure an appropriate error response is sent and false is returned.
func (h *ResourceHandler) handleAllocationCreate(c *gin.Context, resource *models.Resource) bool {
	// ---- 1. Validate spec ----
	if err := validateAllocationSpec(resource.Spec); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return false
	}

	// ---- 2. Resolve resource_ref ----
	ref := specMap(resource.Spec, "resource_ref")
	refKind, _ := ref["kind"].(string)
	refName, _ := ref["name"].(string)
	refNS, _ := ref["namespace"].(string)

	// ---- 3. Determine initial phase ----
	requireConfirm := specBool(resource.Spec, "require_manual_confirm")
	initialPhase := models.PhaseActive
	if requireConfirm {
		initialPhase = models.PhasePending
	}

	// Initialise status
	if resource.Status == nil {
		resource.Status = make(models.JSONB)
	}
	resource.Status["phase"] = initialPhase

	// Sync the convenience label so OneQL can filter by phase.
	ensureLabels(resource)
	labels := resource.Metadata["labels"].(map[string]interface{})
	labels["respool.phase"] = initialPhase

	// ---- 3b. Quota check (OS-04) ----
	consumer, _ := resource.Metadata["labels"].(map[string]interface{})["respool.consumer"].(string)
	allocNS := resource.GetNamespace()
	if consumer != "" {
		if err := h.checkQuota(consumer, allocNS, resource.Spec); err != nil {
			c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
			return false
		}
	}

	// ---- 4 & 5. Transaction: check ref, deduct capacity, create alloc ----
	txErr := h.repo.GormDB().Transaction(func(tx *gorm.DB) error {
		// Look up referenced resource inside the transaction (row-level lock).
		var refResource models.Resource
		err := tx.Where(
			"LOWER(kind) = ? AND metadata->>'name' = ? AND COALESCE(metadata->>'namespace', 'default') = ?",
			strings.ToLower(refKind), refName, refNS,
		).First(&refResource).Error
		if err != nil {
			return fmt.Errorf("referenced resource %s/%s not found in namespace %s", refKind, refName, refNS)
		}

		// If phase is active, deduct capacity.
		if initialPhase == models.PhaseActive {
			if err := deductCapacity(tx, &refResource, resource.Spec); err != nil {
				return err
			}
		}

		// Create the Allocation resource.
		return tx.Create(resource).Error
	})

	if txErr != nil {
		status := http.StatusInternalServerError
		msg := txErr.Error()
		if strings.Contains(msg, "not found") {
			status = http.StatusBadRequest
		} else if strings.Contains(msg, "insufficient capacity") {
			status = http.StatusConflict
		}
		c.JSON(status, gin.H{"error": msg})
		return false
	}

	// Publish events (OS-03).
	if h.bus != nil {
		_ = h.bus.Publish(c.Request.Context(), "resource.created", resource)
		_ = h.bus.Publish(c.Request.Context(), "allocation.created", resource)
	}
	c.JSON(http.StatusCreated, resource)
	return true
}

// ---------- Update-time validation (phase transition + capacity) ----------

// handleAllocationUpdate validates Allocation phase transitions and handles
// capacity restoration when the phase moves to "released".
// Returns true if the update was handled (response already sent).
func (h *ResourceHandler) handleAllocationUpdate(c *gin.Context, existing, updated *models.Resource) bool {
	oldPhase := statusStr(existing.Status, "phase")
	newPhase := statusStr(updated.Status, "phase")

	// If status is not being changed, allow normal update (e.g. usage_reported).
	if newPhase == "" {
		newPhase = oldPhase
		if updated.Status == nil {
			updated.Status = make(models.JSONB)
		}
		updated.Status["phase"] = oldPhase
	}

	// Validate state machine.
	if err := models.ValidatePhaseTransition(oldPhase, newPhase); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return true
	}

	// Sync convenience label.
	ensureLabels(updated)
	labels := updated.Metadata["labels"].(map[string]interface{})
	labels["respool.phase"] = newPhase

	// Detect usage_reported change for event (OS-03).
	oldUsage := toFloat(existing.Status["usage_reported"])
	newUsage := toFloat(updated.Status["usage_reported"])
	usageChanged := newUsage != oldUsage && newUsage > 0

	// Handle settled timestamp.
	if oldPhase != newPhase && newPhase == models.PhaseSettled {
		if updated.Status["settled_at"] == nil {
			updated.Status["settled_at"] = time.Now().Format(time.RFC3339)
		}
	}

	// Handle capacity changes in a transaction.
	needsCapacityChange := false
	switch {
	case oldPhase == models.PhasePending && newPhase == models.PhaseActive:
		needsCapacityChange = true // deduct
	case oldPhase == models.PhaseActive && newPhase == models.PhaseReleased:
		needsCapacityChange = true // restore + invoice
		if updated.Status["released_at"] == nil {
			updated.Status["released_at"] = time.Now().Format(time.RFC3339)
		}
		calculateAndSetInvoice(updated)
	}

	if needsCapacityChange {
		ref := specMap(updated.Spec, "resource_ref")
		refKind, _ := ref["kind"].(string)
		refName, _ := ref["name"].(string)
		refNS, _ := ref["namespace"].(string)

		txErr := h.repo.GormDB().Transaction(func(tx *gorm.DB) error {
			var refResource models.Resource
			err := tx.Where(
				"LOWER(kind) = ? AND metadata->>'name' = ? AND COALESCE(metadata->>'namespace', 'default') = ?",
				strings.ToLower(refKind), refName, refNS,
			).First(&refResource).Error
			if err != nil {
				return fmt.Errorf("referenced resource %s/%s not found", refKind, refName)
			}

			if newPhase == models.PhaseActive {
				if err := deductCapacity(tx, &refResource, updated.Spec); err != nil {
					return err
				}
			} else if newPhase == models.PhaseReleased {
				if err := restoreCapacity(tx, &refResource, updated.Spec); err != nil {
					return err
				}
			}

			// Persist the Allocation update.
			return tx.Save(updated).Error
		})

		if txErr != nil {
			status := http.StatusInternalServerError
			msg := txErr.Error()
			if strings.Contains(msg, "insufficient capacity") {
				status = http.StatusConflict
			}
			c.JSON(status, gin.H{"error": msg})
			return true
		}

		// Publish events.
		if h.bus != nil {
			_ = h.bus.Publish(c.Request.Context(), "resource.updated", updated)
			switch newPhase {
			case models.PhaseActive:
				_ = h.bus.Publish(c.Request.Context(), "allocation.activated", updated)
			case models.PhaseReleased:
				_ = h.bus.Publish(c.Request.Context(), "allocation.released", updated)
			}
		}

		c.JSON(http.StatusOK, updated)
		return true
	}

	// Phase transitions without capacity change (settled, disputed) or
	// usage updates still need event publishing (OS-03).
	if oldPhase != newPhase || usageChanged {
		// Persist inline since we need to publish events after.
		if err := h.repo.Update(updated); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("failed to update resource: %v", err)})
			return true
		}
		if h.bus != nil {
			_ = h.bus.Publish(c.Request.Context(), "resource.updated", updated)
			switch newPhase {
			case models.PhaseSettled:
				_ = h.bus.Publish(c.Request.Context(), "allocation.settled", updated)
			case models.PhaseDisputed:
				_ = h.bus.Publish(c.Request.Context(), "allocation.disputed", updated)
			}
			if usageChanged {
				_ = h.bus.Publish(c.Request.Context(), "allocation.usage_updated", updated)
			}
		}
		c.JSON(http.StatusOK, updated)
		return true
	}

	// No meaningful change — fall through to normal update path.
	return false
}

// ---------- Quota check (OS-04) ----------

// checkQuota looks up a Config named "respool-quota-{consumer}" in the given
// namespace. If found, it validates max_active_allocations.
func (h *ResourceHandler) checkQuota(consumer, namespace string, allocSpec models.JSONB) error {
	quotaName := "respool-quota-" + consumer
	quotaCfg, err := h.repo.GetByKindAndName("Config", quotaName, namespace)
	if err != nil {
		// No quota config → no restriction.
		return nil
	}

	// Check max_active_allocations.
	maxActive := toFloat(quotaCfg.Spec["max_active_allocations"])
	if maxActive > 0 {
		// Count current active allocations for this consumer in the namespace.
		filters := map[string]interface{}{
			"namespace":        namespace,
			"respool.consumer": consumer,
			"respool.phase":    "active",
		}
		result, err := h.repo.List("Allocation", filters, 1, 1)
		if err == nil && result.Total >= int64(maxActive) {
			return fmt.Errorf("quota exceeded: max_active_allocations=%d, current=%d", int(maxActive), result.Total)
		}
	}

	return nil
}

// ---------- Capacity helpers ----------

// deductCapacity decreases spec.capacity.available on the referenced resource.
func deductCapacity(tx *gorm.DB, refResource *models.Resource, allocSpec models.JSONB) error {
	amount := specFloat(allocSpec, "amount", "value")
	if amount <= 0 {
		return fmt.Errorf("allocation amount must be > 0")
	}

	capacity := specMap(refResource.Spec, "capacity")
	if capacity == nil {
		// Resource has no capacity tracking — allow allocation without deduction.
		return nil
	}

	available := toFloat(capacity["available"])
	if available < amount {
		return fmt.Errorf("insufficient capacity: available=%g, requested=%g", available, amount)
	}

	capacity["available"] = available - amount
	refResource.Spec["capacity"] = capacity
	return tx.Save(refResource).Error
}

// restoreCapacity increases spec.capacity.available on the referenced resource.
func restoreCapacity(tx *gorm.DB, refResource *models.Resource, allocSpec models.JSONB) error {
	amount := specFloat(allocSpec, "amount", "value")
	if amount <= 0 {
		return nil
	}

	capacity := specMap(refResource.Spec, "capacity")
	if capacity == nil {
		return nil
	}

	available := toFloat(capacity["available"])
	total := toFloat(capacity["total"])
	newAvailable := available + amount
	if total > 0 && newAvailable > total {
		newAvailable = total
	}

	capacity["available"] = newAvailable
	refResource.Spec["capacity"] = capacity
	return tx.Save(refResource).Error
}

// ---------- Invoice calculation ----------

func calculateAndSetInvoice(alloc *models.Resource) {
	pricing := specMap(alloc.Spec, "pricing")
	if pricing == nil {
		return
	}

	model, _ := pricing["model"].(string)
	unitPrice := toFloat(pricing["unit_price"])
	usage := toFloat(alloc.Status["usage_reported"])

	var invoiceAmount float64
	switch model {
	case "per_unit":
		invoiceAmount = usage * unitPrice
	case "fixed":
		invoiceAmount = unitPrice
	case "tiered":
		invoiceAmount = calculateTiered(pricing, usage)
	default:
		return
	}

	alloc.Status["invoice_amount"] = invoiceAmount
	if currency, ok := pricing["currency"].(string); ok {
		alloc.Status["invoice_currency"] = currency
	}
}

// calculateTiered computes the invoice for a tiered pricing model.
// pricing.tiers is a list of {up_to, unit_price} ordered by up_to ascending.
// The last tier may omit up_to (or set it to 0) meaning "unlimited".
//
// Example tiers: [{up_to: 10, unit_price: 5}, {up_to: 50, unit_price: 3}, {unit_price: 1}]
// Usage 25 → first 10 × 5 = 50, next 15 × 3 = 45, total = 95
func calculateTiered(pricing map[string]interface{}, usage float64) float64 {
	rawTiers, ok := pricing["tiers"].([]interface{})
	if !ok || len(rawTiers) == 0 {
		return 0
	}

	var total float64
	var prev float64 // lower bound of current tier

	for _, raw := range rawTiers {
		tier, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		upTo := toFloat(tier["up_to"])
		price := toFloat(tier["unit_price"])

		if usage <= prev {
			break
		}

		if upTo <= 0 {
			// Last tier (unlimited): charge remaining usage at this price.
			total += (usage - prev) * price
			return total
		}

		qty := upTo - prev
		if usage < upTo {
			qty = usage - prev
		}
		total += qty * price
		prev = upTo
	}

	return total
}

// ---------- Spec validation ----------

func validateAllocationSpec(spec models.JSONB) error {
	// resource_ref
	ref := specMap(spec, "resource_ref")
	if ref == nil {
		return fmt.Errorf("spec.resource_ref is required")
	}
	for _, field := range []string{"kind", "name", "namespace"} {
		if s, _ := ref[field].(string); s == "" {
			return fmt.Errorf("spec.resource_ref.%s is required", field)
		}
	}

	// amount
	amountMap := specMap(spec, "amount")
	if amountMap == nil {
		return fmt.Errorf("spec.amount is required")
	}
	if toFloat(amountMap["value"]) <= 0 {
		return fmt.Errorf("spec.amount.value must be > 0")
	}
	if s, _ := amountMap["unit"].(string); s == "" {
		return fmt.Errorf("spec.amount.unit is required")
	}

	// pricing
	pricing := specMap(spec, "pricing")
	if pricing == nil {
		return fmt.Errorf("spec.pricing is required")
	}
	if s, _ := pricing["model"].(string); s == "" {
		return fmt.Errorf("spec.pricing.model is required")
	}
	if toFloat(pricing["unit_price"]) < 0 {
		return fmt.Errorf("spec.pricing.unit_price must be >= 0")
	}
	if s, _ := pricing["currency"].(string); s == "" {
		return fmt.Errorf("spec.pricing.currency is required")
	}

	// lease
	lease := specMap(spec, "lease")
	if lease == nil {
		return fmt.Errorf("spec.lease is required")
	}
	startStr, _ := lease["start"].(string)
	if startStr == "" {
		return fmt.Errorf("spec.lease.start is required")
	}
	start, err := time.Parse(time.RFC3339, startStr)
	if err != nil {
		return fmt.Errorf("spec.lease.start must be RFC 3339 format: %v", err)
	}
	// Allow 5 minutes clock skew.
	if start.Before(time.Now().Add(-5 * time.Minute)) {
		return fmt.Errorf("spec.lease.start cannot be more than 5 minutes in the past")
	}
	if endStr, _ := lease["end"].(string); endStr != "" {
		end, err := time.Parse(time.RFC3339, endStr)
		if err != nil {
			return fmt.Errorf("spec.lease.end must be RFC 3339 format: %v", err)
		}
		if !end.After(start) {
			return fmt.Errorf("spec.lease.end must be after spec.lease.start")
		}
	}

	return nil
}

// ---------- Utility helpers ----------

func specMap(spec models.JSONB, key string) map[string]interface{} {
	if spec == nil {
		return nil
	}
	if m, ok := spec[key].(map[string]interface{}); ok {
		return m
	}
	return nil
}

func specBool(spec models.JSONB, key string) bool {
	if spec == nil {
		return false
	}
	if b, ok := spec[key].(bool); ok {
		return b
	}
	return false
}

func specFloat(spec models.JSONB, keys ...string) float64 {
	var current interface{} = map[string]interface{}(spec)
	for _, key := range keys {
		m, ok := current.(map[string]interface{})
		if !ok {
			return 0
		}
		current = m[key]
	}
	return toFloat(current)
}

func toFloat(v interface{}) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case float32:
		return float64(n)
	case int:
		return float64(n)
	case int64:
		return float64(n)
	case json.Number:
		f, _ := n.Float64()
		return f
	case string:
		f, _ := strconv.ParseFloat(n, 64)
		return f
	}
	return 0
}

func statusStr(status models.JSONB, key string) string {
	if status == nil {
		return ""
	}
	if s, ok := status[key].(string); ok {
		return s
	}
	return ""
}

func ensureLabels(resource *models.Resource) {
	if resource.Metadata == nil {
		resource.Metadata = make(models.JSONB)
	}
	labels, ok := resource.Metadata["labels"].(map[string]interface{})
	if !ok || labels == nil {
		labels = make(map[string]interface{})
		resource.Metadata["labels"] = labels
	}
}
