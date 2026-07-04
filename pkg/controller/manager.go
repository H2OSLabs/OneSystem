package controller

import (
	"context"
	"log"

	"github.com/h2os/onesystem/pkg/controller/teleport"
	"github.com/h2os/onesystem/pkg/db"
	"github.com/h2os/onesystem/pkg/drivers"
	"github.com/h2os/onesystem/pkg/eventbus"
	"github.com/h2os/onesystem/pkg/models"
)

// Manager manages drivers and handles events.
type Manager struct {
	bus      eventbus.Bus
	repo     *db.ResourceRepository
	drivers  map[string]drivers.Driver
	teleport *teleport.Controller
}

// NewManager creates a new controller manager.
func NewManager(bus eventbus.Bus, repo *db.ResourceRepository) *Manager {
	return &Manager{
		bus:      bus,
		repo:     repo,
		drivers:  make(map[string]drivers.Driver),
		teleport: teleport.NewController(""), // Default path
	}
}

// RegisterDriver registers a driver.
func (m *Manager) RegisterDriver(driver drivers.Driver) {
	m.drivers[driver.Name()] = driver
}

// Start subscribes to events and starts the controller loop.
func (m *Manager) Start(ctx context.Context) error {
	// Reconcile on Created and Updated
	if err := m.bus.Subscribe("resource.created", m.handleReconcile); err != nil {
		return err
	}
	if err := m.bus.Subscribe("resource.updated", m.handleReconcile); err != nil {
		return err
	}

	// Delete on Deleted
	if err := m.bus.Subscribe("resource.deleted", m.handleDelete); err != nil {
		return err
	}

	return nil
}

// handleReconcile handles Created and Updated events.
func (m *Manager) handleReconcile(ctx context.Context, event interface{}) error {
	resource, ok := event.(*models.Resource)
	if !ok {
		return nil
	}

	// Generic driver routing: match by spec.provider field.
	// This is the preferred mechanism for all new drivers (oneapi, etc.).
	if provider, ok := resource.Spec["provider"].(string); ok && provider != "" {
		if d, exists := m.drivers[provider]; exists {
			log.Printf("[controller] reconcile kind=%s name=%s provider=%s", resource.Kind, resource.Metadata["name"], provider)
			updatedResource, modified, err := d.Reconcile(ctx, resource)
			if err != nil {
				log.Printf("[controller] reconcile error kind=%s name=%s: %v", resource.Kind, resource.Metadata["name"], err)
				return err
			}
			if modified && updatedResource != nil {
				if err := m.repo.Update(updatedResource); err != nil {
					return err
				}
			}
			return nil
		}
	}

	// Legacy Kind-based routing (Container → docker, Machine → teleport).
	if resource.Kind == "Container" {
		if d, ok := m.drivers["docker"]; ok {
			updatedResource, modified, err := d.Reconcile(ctx, resource)
			if err != nil {
				return err
			}
			if modified && updatedResource != nil {
				if err := m.repo.Update(updatedResource); err != nil {
					return err
				}
			}
			return nil
		}
	}

	if resource.Kind == "Machine" {
		if err := m.teleport.Reconcile(ctx, resource); err != nil {
			return err
		}
	}

	return nil
}

// handleDelete handles Deleted events.
func (m *Manager) handleDelete(ctx context.Context, event interface{}) error {
	resource, ok := event.(*models.Resource)
	if !ok {
		return nil
	}

	// Generic driver routing by spec.provider.
	if provider, ok := resource.Spec["provider"].(string); ok && provider != "" {
		if d, exists := m.drivers[provider]; exists {
			return d.Delete(ctx, resource)
		}
	}

	// Legacy Kind-based routing.
	if resource.Kind == "Container" {
		if d, ok := m.drivers["docker"]; ok {
			return d.Delete(ctx, resource)
		}
	}
	return nil
}
