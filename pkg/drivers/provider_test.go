package drivers

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// MockProvider is a mock implementation of the Provider interface for testing.
type MockProvider struct {
	mock.Mock
}

func (m *MockProvider) Name() string {
	args := m.Called()
	return args.String(0)
}

func (m *MockProvider) CreateInstance(ctx context.Context, req CreateRequest) (*Instance, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*Instance), args.Error(1)
}

func (m *MockProvider) DeleteInstance(ctx context.Context, id string) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockProvider) ListInstances(ctx context.Context) ([]Instance, error) {
	args := m.Called(ctx)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]Instance), args.Error(1)
}

func (m *MockProvider) GetInstance(ctx context.Context, id string) (*Instance, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*Instance), args.Error(1)
}

func (m *MockProvider) GetSSHInfo(ctx context.Context, id string) (*SSHInfo, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*SSHInfo), args.Error(1)
}

func TestProviderInterface(t *testing.T) {
	// Verify that MockProvider implements Provider
	var _ Provider = (*MockProvider)(nil)

	mockProvider := new(MockProvider)

	// Test Case: Create Instance
	req := CreateRequest{
		Name:   "test-node",
		Image:  "ubuntu:22.04",
		Flavor: "2c4g",
		Region: "cn-hangzhou",
	}

	expectedInstance := &Instance{
		ID:        "i-12345678",
		Name:      "test-node",
		Provider:  "mock",
		Status:    InstanceStatusRunning,
		CreatedAt: time.Now(),
	}

	// Setup expectations
	mockProvider.On("CreateInstance", mock.Anything, req).Return(expectedInstance, nil)

	// Execute
	instance, err := mockProvider.CreateInstance(context.Background(), req)

	// Assert
	assert.NoError(t, err)
	assert.Equal(t, "i-12345678", instance.ID)
	assert.Equal(t, InstanceStatusRunning, instance.Status)

	// Verify expectations
	mockProvider.AssertExpectations(t)
}
