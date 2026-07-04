package handlers

import (
	"context"
	"log"
	"strings"
	"time"

	"github.com/h2os/onesystem/pkg/db"
	"github.com/h2os/onesystem/pkg/eventbus"
	"github.com/h2os/onesystem/pkg/models"
	"gorm.io/gorm"
)

// LeaseExpiryChecker periodically scans active Allocations whose
// spec.lease.end has passed and auto-releases them. It restores capacity
// on the referenced resource and calculates the invoice, exactly like
// a manual release via the API.
type LeaseExpiryChecker struct {
	repo     *db.ResourceRepository
	bus      eventbus.Bus
	interval time.Duration
}

// NewLeaseExpiryChecker creates a checker that runs every interval.
// A typical production interval is 1–5 minutes.
func NewLeaseExpiryChecker(repo *db.ResourceRepository, bus eventbus.Bus, interval time.Duration) *LeaseExpiryChecker {
	return &LeaseExpiryChecker{
		repo:     repo,
		bus:      bus,
		interval: interval,
	}
}

// Start begins the background loop. It blocks until ctx is cancelled.
func (l *LeaseExpiryChecker) Start(ctx context.Context) {
	log.Printf("[lease-expiry] checker started (interval=%s)", l.interval)
	ticker := time.NewTicker(l.interval)
	defer ticker.Stop()

	// Run once immediately on startup.
	l.check(ctx)

	for {
		select {
		case <-ctx.Done():
			log.Println("[lease-expiry] checker stopped")
			return
		case <-ticker.C:
			l.check(ctx)
		}
	}
}

// check finds expired active allocations and AITokens and releases them.
func (l *LeaseExpiryChecker) check(ctx context.Context) {
	now := time.Now().UTC()

	// Check Allocation lease expiry
	expired, err := l.findExpiredAllocations(now)
	if err != nil {
		log.Printf("[lease-expiry] scan error: %v", err)
	} else {
		for _, alloc := range expired {
			name, _ := alloc.Metadata["name"].(string)
			ns := alloc.GetNamespace()
			log.Printf("[lease-expiry] releasing expired allocation %s/%s (lease.end passed)", ns, name)

			if err := l.releaseAllocation(ctx, &alloc, now); err != nil {
				log.Printf("[lease-expiry] failed to release %s/%s: %v", ns, name, err)
			}
		}
	}

	// Check AIToken expiry
	expiredTokens, err := l.findExpiredAITokens(now)
	if err != nil {
		log.Printf("[lease-expiry] AIToken scan error: %v", err)
	} else {
		for _, token := range expiredTokens {
			name, _ := token.Metadata["name"].(string)
			ns := token.GetNamespace()
			log.Printf("[lease-expiry] marking AIToken %s/%s as expired", ns, name)

			if err := l.expireAIToken(ctx, &token, now); err != nil {
				log.Printf("[lease-expiry] failed to expire AIToken %s/%s: %v", ns, name, err)
			}
		}
	}
}

// findExpiredAllocations queries for active Allocations whose lease.end is
// in the past. It uses a raw JSONB query because lease.end is stored inside
// spec.lease.end as a text timestamp.
func (l *LeaseExpiryChecker) findExpiredAllocations(now time.Time) ([]models.Resource, error) {
	var resources []models.Resource
	nowStr := now.Format(time.RFC3339)

	err := l.repo.GormDB().
		Where("LOWER(kind) = ?", "allocation").
		Where("status->>'phase' = ?", "active").
		Where("spec->'lease'->>'end' != ''").
		Where("spec->'lease'->>'end' <= ?", nowStr).
		Find(&resources).Error

	return resources, err
}

// findExpiredAITokens queries for active AIToken resources whose
// spec.expiredAt is in the past.
func (l *LeaseExpiryChecker) findExpiredAITokens(now time.Time) ([]models.Resource, error) {
	var resources []models.Resource
	nowStr := now.Format(time.RFC3339)

	err := l.repo.GormDB().
		Where("LOWER(kind) = ?", "aitoken").
		Where("status->>'phase' = ?", "Active").
		Where("spec->>'expiredAt' != ''").
		Where("spec->>'expiredAt' <= ?", nowStr).
		Find(&resources).Error

	return resources, err
}

// expireAIToken marks an AIToken as Expired and publishes an event
// so the OneAPIAdapter can handle quota refund.
func (l *LeaseExpiryChecker) expireAIToken(ctx context.Context, token *models.Resource, now time.Time) error {
	if token.Status == nil {
		token.Status = models.JSONB{}
	}
	token.Status["phase"] = "Expired"
	token.Status["expiredReason"] = "lease_expired"
	token.Status["expiredMarkAt"] = now.Format(time.RFC3339)

	if err := l.repo.GormDB().Save(token).Error; err != nil {
		return err
	}

	if l.bus != nil {
		_ = l.bus.Publish(ctx, "resource.updated", token)
	}
	return nil
}

// releaseAllocation transitions an allocation from active → released,
// restores capacity, and computes the invoice.
func (l *LeaseExpiryChecker) releaseAllocation(ctx context.Context, alloc *models.Resource, now time.Time) error {
	return l.repo.GormDB().Transaction(func(tx *gorm.DB) error {
		// Restore capacity on referenced resource.
		ref := specMap(alloc.Spec, "resource_ref")
		if ref != nil {
			refKind, _ := ref["kind"].(string)
			refName, _ := ref["name"].(string)
			refNS, _ := ref["namespace"].(string)

			var refResource models.Resource
			err := tx.Where(
				"LOWER(kind) = ? AND metadata->>'name' = ? AND COALESCE(metadata->>'namespace', 'default') = ?",
				strings.ToLower(refKind), refName, refNS,
			).First(&refResource).Error
			if err == nil {
				if restoreErr := restoreCapacity(tx, &refResource, alloc.Spec); restoreErr != nil {
					log.Printf("[lease-expiry] capacity restore warning: %v", restoreErr)
				}
			}
		}

		// Update allocation phase to released.
		if alloc.Status == nil {
			alloc.Status = models.JSONB{}
		}
		alloc.Status["phase"] = models.PhaseReleased
		alloc.Status["release_reason"] = "lease_expired"
		alloc.Status["released_at"] = now.Format(time.RFC3339)

		// Calculate invoice.
		calculateAndSetInvoice(alloc)

		// Update label.
		ensureLabels(alloc)
		labels := alloc.Metadata["labels"].(map[string]interface{})
		labels["respool.phase"] = models.PhaseReleased

		// Persist.
		if err := tx.Save(alloc).Error; err != nil {
			return err
		}

		// Publish event.
		if l.bus != nil {
			_ = l.bus.Publish(ctx, "allocation.released", alloc)
		}

		return nil
	})
}
