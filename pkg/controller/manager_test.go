package controller

import (
	"context"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/h2os/onesystem/pkg/db"
	"github.com/h2os/onesystem/pkg/drivers"
	"github.com/h2os/onesystem/pkg/eventbus"
	"github.com/h2os/onesystem/pkg/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"gorm.io/gorm"
)

// MockDriver
type MockDriver struct {
	mock.Mock
}

func (m *MockDriver) Name() string {
	return "docker"
}

func (m *MockDriver) Reconcile(ctx context.Context, r *models.Resource) (*models.Resource, bool, error) {
	args := m.Called(ctx, r)
	if res := args.Get(0); res != nil {
		return res.(*models.Resource), args.Bool(1), args.Error(2)
	}
	return nil, args.Bool(1), args.Error(2)
}

func (m *MockDriver) Delete(ctx context.Context, r *models.Resource) error {
	args := m.Called(ctx, r)
	return args.Error(0)
}

func (m *MockDriver) ListInstances(ctx context.Context) ([]drivers.Instance, error) {
	return nil, nil
}
func (m *MockDriver) CreateInstance(ctx context.Context, req drivers.CreateRequest) (*drivers.Instance, error) {
	return nil, nil
}
func (m *MockDriver) DeleteInstance(ctx context.Context, id string) error {
	return nil
}
func (m *MockDriver) GetInstance(ctx context.Context, id string) (*drivers.Instance, error) {
	return nil, nil
}
func (m *MockDriver) GetSSHInfo(ctx context.Context, id string) (*drivers.SSHInfo, error) {
	return nil, nil
}

func setupTestDB(t *testing.T) *db.ResourceRepository {
	d, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open db: %v", err)
	}
	d.AutoMigrate(&models.Resource{})
	return db.NewResourceRepository(d)
}

func TestManager_Reconcile(t *testing.T) {
	bus := eventbus.NewMemoryBus()
	repo := setupTestDB(t)
	mgr := NewManager(bus, repo)

	mockDriver := new(MockDriver)
	mgr.RegisterDriver(mockDriver)

	ctx := context.Background()
	mgr.Start(ctx)

	// Mock expectation
	mockDriver.On("Reconcile", mock.Anything, mock.Anything).Return(nil, false, nil)

	// Publish event
	res := &models.Resource{
		Kind: "Container",
		Metadata: models.JSONB{
			"name": "test-container",
		},
	}
	bus.Publish(context.Background(), "resource.created", res)

	// Wait for async processing
	time.Sleep(100 * time.Millisecond)

	mockDriver.AssertExpectations(t)
}

func TestManager_TeleportSync(t *testing.T) {
	bus := eventbus.NewMemoryBus()
	repo := setupTestDB(t)
	mgr := NewManager(bus, repo)

	// No drivers needed, Teleport is built-in

	ctx := context.Background()
	mgr.Start(ctx)

	// Publish Machine event
	res := &models.Resource{
		Kind: "Machine",
		Metadata: models.JSONB{
			"name": "test-node",
			"labels": map[string]interface{}{
				"env": "prod",
			},
		},
	}

	// We just expect no panic and implicitly that Reconcile logic runs
	// Since Teleport controller is a stub structure in this test context,
	// we assume success if no error is logged (which we can't easily capture here without capturing stdout).
	// This mainly tests the routing logic in Manager.
	err := bus.Publish(context.Background(), "resource.updated", res)
	assert.NoError(t, err)

	time.Sleep(100 * time.Millisecond)
}
