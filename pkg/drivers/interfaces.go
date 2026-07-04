package drivers

import (
	"context"

	"github.com/h2os/onesystem/pkg/models"
)

// Driver defines the interface for infrastructure drivers.
// Drivers are responsible for reconciling the state of resources
// with the actual infrastructure (e.g., Docker, Kubernetes, Cloud).
type Driver interface {
	// Name returns the unique name of the driver.
	Name() string

	// Reconcile ensures the external state matches the resource spec.
	// It returns the updated resource (if status changed), a boolean indicating if change occurred, and error.
	Reconcile(ctx context.Context, resource *models.Resource) (*models.Resource, bool, error)

	// Delete cleans up the external resources associated with the resource.
	Delete(ctx context.Context, resource *models.Resource) error
}
