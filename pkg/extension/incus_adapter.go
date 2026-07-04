package extension

import (
	"context"
	"fmt"
	"log"

	"github.com/h2os/onesystem/pkg/drivers"
	"github.com/h2os/onesystem/pkg/drivers/incus"
	"github.com/h2os/onesystem/pkg/eventbus"
	"github.com/h2os/onesystem/pkg/models"
)

// IncusAdapter subscribes to resource events and syncs with Incus.
// It manages VM/Container lifecycle via the IncusProvider and maps
// OneSystem namespaces to Incus labels for project-like isolation.
type IncusAdapter struct {
	bus      eventbus.Bus
	provider *incus.IncusProvider
}

// NewIncusAdapter creates a new IncusAdapter backed by a real IncusProvider.
func NewIncusAdapter(bus eventbus.Bus, provider *incus.IncusProvider) *IncusAdapter {
	return &IncusAdapter{bus: bus, provider: provider}
}

// Register subscribes to resource lifecycle events.
func (a *IncusAdapter) Register() error {
	if err := a.bus.Subscribe("resource.created", a.onResourceCreated); err != nil {
		return err
	}
	if err := a.bus.Subscribe("resource.updated", a.onResourceUpdated); err != nil {
		return err
	}
	if err := a.bus.Subscribe("resource.deleted", a.onResourceDeleted); err != nil {
		return err
	}
	if err := a.bus.Subscribe("namespace.member_added", a.onNamespaceMemberAdded); err != nil {
		return err
	}
	log.Printf("[IncusAdapter] Registered for resource events (provider: %s)", a.provider.Name())
	return nil
}

func (a *IncusAdapter) onResourceCreated(ctx context.Context, event interface{}) error {
	resource, ok := event.(*models.Resource)
	if !ok {
		return nil
	}
	if !isIncusKind(resource.Kind) {
		return nil
	}

	namespace := resource.GetNamespace()
	name := resource.GetName()

	req := drivers.CreateRequest{
		Name:   name,
		Labels: map[string]string{"onesystem.namespace": namespace},
	}
	if img, ok := resource.Spec["image"].(string); ok {
		req.Image = img
	}
	if sku, ok := resource.Spec["sku"].(string); ok {
		req.Flavor = sku
	}
	if userData, ok := resource.Spec["userData"].(string); ok {
		req.UserData = userData
	}
	if sshKey, ok := resource.Spec["sshKey"].(string); ok {
		req.SSHKey = sshKey
	}
	// Propagate resource labels (label "type=vm" triggers VM type in IncusProvider)
	for k, v := range resource.GetLabels() {
		req.Labels[k] = v
	}

	instance, err := a.provider.CreateInstance(ctx, req)
	if err != nil {
		log.Printf("[IncusAdapter] Failed to create instance %s/%s: %v", resource.Kind, name, err)
		return fmt.Errorf("incus create %s: %w", name, err)
	}

	log.Printf("[IncusAdapter] Created instance %s in namespace %s (status: %s)", instance.Name, namespace, instance.Status)
	return nil
}

func (a *IncusAdapter) onResourceUpdated(ctx context.Context, event interface{}) error {
	resource, ok := event.(*models.Resource)
	if !ok {
		return nil
	}
	if !isIncusKind(resource.Kind) {
		return nil
	}

	name := resource.GetName()

	// Check if instance already exists; if not, create it.
	existing, err := a.provider.GetInstance(ctx, name)
	if err != nil || existing == nil {
		return a.onResourceCreated(ctx, event)
	}

	log.Printf("[IncusAdapter] Resource updated: %s/%s (current Incus status: %s)", resource.Kind, name, existing.Status)
	return nil
}

func (a *IncusAdapter) onResourceDeleted(ctx context.Context, event interface{}) error {
	resource, ok := event.(*models.Resource)
	if !ok {
		return nil
	}
	if !isIncusKind(resource.Kind) {
		return nil
	}

	name := resource.GetName()

	if err := a.provider.DeleteInstance(ctx, name); err != nil {
		log.Printf("[IncusAdapter] Failed to delete instance %s: %v", name, err)
		return fmt.Errorf("incus delete %s: %w", name, err)
	}

	log.Printf("[IncusAdapter] Deleted instance %s", name)
	return nil
}

func (a *IncusAdapter) onNamespaceMemberAdded(ctx context.Context, event interface{}) error {
	member, ok := event.(*models.NamespaceMember)
	if !ok {
		return nil
	}
	// Incus OSS does not have per-user project ACLs.
	// Namespace isolation is enforced via the "onesystem.namespace" label.
	log.Printf("[IncusAdapter] Namespace member event: user %s → namespace %s (role: %s) — label-based isolation",
		member.UserID, member.Namespace, member.Role)
	return nil
}

// isIncusKind returns true for resource kinds managed by Incus.
func isIncusKind(kind string) bool {
	return kind == "VM" || kind == "Container" || kind == "IncusInstance"
}
