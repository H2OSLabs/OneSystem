package drivers

import (
	"context"
	"fmt"
	"time"

	"github.com/h2os/onesystem/pkg/models"
)

// GenericDriver adapts a specific Cloud Provider to the Manager's Driver interface.
type GenericDriver struct {
	provider Provider
}

func NewGenericDriver(p Provider) *GenericDriver {
	return &GenericDriver{provider: p}
}

func (d *GenericDriver) Name() string {
	return d.provider.Name()
}

func (d *GenericDriver) Reconcile(ctx context.Context, resource *models.Resource) (*models.Resource, bool, error) {
	// 1. Check if resource belongs to this provider
	if resource.Spec["provider"] != d.Name() {
		return nil, false, nil // Should not happen if Manager routes correctly, but good safety
	}

	// 2. Check if instance exists
	// We use Resource Name == Instance Name for simplicity in Phase 2
	instanceName := resource.GetName()
	existing, err := d.provider.GetInstance(ctx, instanceName)

	if err == nil && existing != nil {
		// Exists. Check status.
		// For MVP, we just update status if changed.
		// We do NOT support updates to Spec (resize, etc) in this generic driver yet.
		// Just sync status.

		modified := false
		if resource.Status == nil {
			resource.Status = make(map[string]interface{})
		}

		currentPhase, _ := resource.Status["phase"].(string)
		newPhase := string(existing.Status)

		if currentPhase != newPhase {
			resource.Status["phase"] = newPhase
			modified = true
		}

		// Sync Key Info (IP)
		if existing.PrivateIP != "" {
			oldIP, _ := resource.Status["private_ip"].(string)
			if oldIP != existing.PrivateIP {
				resource.Status["private_ip"] = existing.PrivateIP
				modified = true
			}
		}

		return resource, modified, nil
	}

	// 3. Not Found -> Create
	// Map Spec to CreateRequest
	req := CreateRequest{
		Name: instanceName,
	}

	if img, ok := resource.Spec["image"].(string); ok {
		req.Image = img
	}
	if sku, ok := resource.Spec["sku"].(string); ok {
		req.Flavor = sku // Sku maps to flavor/profile
	}
	if userData, ok := resource.Spec["userData"].(string); ok {
		req.UserData = userData
	}
	if sshKey, ok := resource.Spec["sshKey"].(string); ok {
		req.SSHKey = sshKey
	}

	// Labels
	req.Labels = make(map[string]string)
	for k, v := range resource.GetLabels() {
		req.Labels[k] = v
	}

	// Execute Create
	createdInstance, err := d.provider.CreateInstance(ctx, req)
	if err != nil {
		return nil, false, fmt.Errorf("failed to create instance: %w", err)
	}

	// Update Status
	if resource.Status == nil {
		resource.Status = make(map[string]interface{})
	}
	resource.Status["phase"] = string(createdInstance.Status)
	resource.Status["created_at"] = createdInstance.CreatedAt.Format(time.RFC3339)

	return resource, true, nil
}

func (d *GenericDriver) Delete(ctx context.Context, resource *models.Resource) error {
	return d.provider.DeleteInstance(ctx, resource.GetName())
}
