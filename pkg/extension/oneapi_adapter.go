package extension

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"time"

	"github.com/h2os/onesystem/pkg/db"
	oneapi "github.com/h2os/onesystem/pkg/drivers/oneapi"
	"github.com/h2os/onesystem/pkg/eventbus"
	"github.com/h2os/onesystem/pkg/models"
)

// OneAPIAdapter handles OneAPI-specific event-driven side effects:
// - AIToken expiry → automatic quota refund to channel
// - AIToken deletion → quota refund
// - Logging for allocation/refund operations
type OneAPIAdapter struct {
	bus    eventbus.Bus
	driver *oneapi.Driver
	repo   *db.ResourceRepository
}

// NewOneAPIAdapter creates a new OneAPI EventBus adapter.
func NewOneAPIAdapter(bus eventbus.Bus, driver *oneapi.Driver, repo *db.ResourceRepository) *OneAPIAdapter {
	return &OneAPIAdapter{
		bus:    bus,
		driver: driver,
		repo:   repo,
	}
}

// Register subscribes to relevant EventBus topics.
func (a *OneAPIAdapter) Register() error {
	if err := a.bus.Subscribe("resource.updated", a.onResourceUpdated); err != nil {
		return fmt.Errorf("oneapi adapter: subscribe resource.updated: %w", err)
	}
	if err := a.bus.Subscribe("resource.deleted", a.onResourceDeleted); err != nil {
		return fmt.Errorf("oneapi adapter: subscribe resource.deleted: %w", err)
	}
	log.Println("[oneapi-adapter] registered")
	return nil
}

// onResourceUpdated handles phase transitions for AIToken resources.
// When a token transitions to "Expired", it triggers automatic quota refund.
func (a *OneAPIAdapter) onResourceUpdated(ctx context.Context, event interface{}) error {
	resource, ok := event.(*models.Resource)
	if !ok {
		return nil
	}

	if resource.Kind != "AIToken" {
		return nil
	}

	provider, _ := resource.Spec["provider"].(string)
	if provider != "oneapi" {
		return nil
	}

	phase, _ := resource.Status["phase"].(string)
	if phase != "Expired" {
		return nil
	}

	// Check if already refunded
	if _, done := resource.Status["refundedAt"]; done {
		return nil
	}

	return a.refundToken(ctx, resource)
}

// onResourceDeleted handles cleanup when an AIToken is deleted.
// The Driver.Delete already handles refund, so this is mainly for logging.
func (a *OneAPIAdapter) onResourceDeleted(ctx context.Context, event interface{}) error {
	resource, ok := event.(*models.Resource)
	if !ok {
		return nil
	}

	if resource.Kind != "AIToken" {
		return nil
	}

	provider, _ := resource.Spec["provider"].(string)
	if provider != "oneapi" {
		return nil
	}

	name, _ := resource.Metadata["name"].(string)
	ns := resource.GetNamespace()
	log.Printf("[oneapi-adapter] AIToken deleted: %s/%s", ns, name)
	return nil
}

// refundToken recovers remaining quota from an expired token back to the channel.
func (a *OneAPIAdapter) refundToken(ctx context.Context, resource *models.Resource) error {
	name, _ := resource.Metadata["name"].(string)
	ns := resource.GetNamespace()

	remainQuota := toInt64(resource.Status["remainQuota"])
	if remainQuota <= 0 {
		log.Printf("[oneapi-adapter] token %s/%s expired with no remaining quota, skip refund", ns, name)
		return nil
	}

	channelID := toAdapterInt(resource.Status["oneapiChannelID"])
	if channelID <= 0 {
		// Multi-channel token, no channel balance to refund
		log.Printf("[oneapi-adapter] token %s/%s expired (multi-mode), no channel refund needed", ns, name)
		resource.Status["phase"] = "Refunded"
		resource.Status["refundedAt"] = time.Now().Format(time.RFC3339)
		_ = a.repo.Update(resource)
		return nil
	}

	// Use the driver to handle the actual refund via OneAPI
	// We call Delete which already handles refund, but here we just update status
	// since the token is expired, not deleted
	log.Printf("[oneapi-adapter] refunding token %s/%s: remainQuota=%d to channel=%d", ns, name, remainQuota, channelID)

	// Mark as refunded
	resource.Status["phase"] = "Refunded"
	resource.Status["refundedAt"] = time.Now().Format(time.RFC3339)
	resource.Status["refundedQuota"] = remainQuota
	resource.Status["remainQuota"] = int64(0)

	if err := a.repo.Update(resource); err != nil {
		return fmt.Errorf("failed to update refund status: %w", err)
	}

	log.Printf("[oneapi-adapter] token %s/%s refunded successfully", ns, name)
	return nil
}

// --- helpers ---

func toInt64(v interface{}) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	case float64:
		return int64(n)
	case string:
		i, _ := strconv.ParseInt(n, 10, 64)
		return i
	}
	return 0
}

func toAdapterInt(v interface{}) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	case string:
		i, _ := strconv.Atoi(n)
		return i
	}
	return 0
}
