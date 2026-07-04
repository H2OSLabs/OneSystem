package controller

import (
	"context"
	"testing"
	"time"

	"github.com/h2os/onesystem/pkg/drivers"
	"github.com/h2os/onesystem/pkg/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// --- Mock Provider ---

type mockProvider struct {
	name      string
	instances []drivers.Instance
}

func (m *mockProvider) Name() string { return m.name }
func (m *mockProvider) CreateInstance(ctx context.Context, req drivers.CreateRequest) (*drivers.Instance, error) {
	return nil, nil
}
func (m *mockProvider) DeleteInstance(ctx context.Context, id string) error { return nil }
func (m *mockProvider) ListInstances(ctx context.Context) ([]drivers.Instance, error) {
	return m.instances, nil
}
func (m *mockProvider) GetInstance(ctx context.Context, id string) (*drivers.Instance, error) {
	for _, inst := range m.instances {
		if inst.Name == id {
			return &inst, nil
		}
	}
	return nil, nil
}
func (m *mockProvider) GetSSHInfo(ctx context.Context, id string) (*drivers.SSHInfo, error) {
	return nil, nil
}

// --- Mock EventBus ---

type mockBus struct {
	published []publishedEvent
}

type publishedEvent struct {
	topic string
	event interface{}
}

func (b *mockBus) Publish(ctx context.Context, topic string, event interface{}) error {
	b.published = append(b.published, publishedEvent{topic, event})
	return nil
}
func (b *mockBus) Subscribe(topic string, handler func(context.Context, interface{}) error) error {
	return nil
}
func (b *mockBus) Close() error { return nil }

// --- Tests ---

func TestParseDiscoveryConfig(t *testing.T) {
	spec := models.JSONB{
		"discovery": map[string]interface{}{
			"enabled":  true,
			"provider": "incus",
			"interval": "3m",
			"match": map[string]interface{}{
				"name_patterns": []interface{}{"gpu-*", "compute-*"},
			},
			"defaults": map[string]interface{}{
				"kind": "IncusInstance",
				"labels": map[string]interface{}{
					"pool": "gpu",
					"env":  "prod",
				},
				"spec": map[string]interface{}{
					"pricing": map[string]interface{}{
						"model":      "per_unit",
						"unit_price": 8,
						"currency":   "USDT",
					},
				},
			},
		},
	}

	cfg, err := parseDiscoveryConfig(spec)
	require.NoError(t, err)
	assert.True(t, cfg.Enabled)
	assert.Equal(t, "incus", cfg.Provider)
	assert.Equal(t, 3*time.Minute, cfg.Interval)
	assert.Equal(t, []string{"gpu-*", "compute-*"}, cfg.Match.NamePatterns)
	assert.Equal(t, "IncusInstance", cfg.Defaults.Kind)
	assert.Equal(t, "gpu", cfg.Defaults.Labels["pool"])
	assert.Equal(t, "prod", cfg.Defaults.Labels["env"])
	assert.NotNil(t, cfg.Defaults.Spec["pricing"])
}

func TestParseDiscoveryConfig_Disabled(t *testing.T) {
	spec := models.JSONB{
		"discovery": map[string]interface{}{
			"enabled": false,
		},
	}
	cfg, err := parseDiscoveryConfig(spec)
	require.NoError(t, err)
	assert.False(t, cfg.Enabled)
}

func TestParseDiscoveryConfig_NoDiscovery(t *testing.T) {
	spec := models.JSONB{
		"display_name": "test",
	}
	cfg, err := parseDiscoveryConfig(spec)
	require.NoError(t, err)
	assert.False(t, cfg.Enabled)
}

func TestFilterInstances(t *testing.T) {
	instances := []drivers.Instance{
		{Name: "gpu-node-01"},
		{Name: "gpu-node-02"},
		{Name: "compute-web-01"},
		{Name: "db-server-01"},
	}

	tests := []struct {
		name     string
		patterns []string
		expected int
	}{
		{"wildcard matches all", []string{"*"}, 4},
		{"gpu prefix", []string{"gpu-*"}, 2},
		{"multiple patterns", []string{"gpu-*", "db-*"}, 3},
		{"exact match", []string{"compute-web-01"}, 1},
		{"no match", []string{"nonexistent-*"}, 0},
		{"empty patterns matches all", []string{}, 4},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			match := matchConfig{NamePatterns: tt.patterns}
			result := filterInstances(instances, match)
			assert.Len(t, result, tt.expected)
		})
	}
}

func TestSyncResourceStatus(t *testing.T) {
	now := time.Now().UTC()

	t.Run("updates phase", func(t *testing.T) {
		res := &models.Resource{
			Spec:   models.JSONB{"host": map[string]interface{}{"ip": "10.0.1.1"}},
			Status: models.JSONB{"phase": "Stopped"},
		}
		inst := drivers.Instance{
			Name:   "test",
			Status: drivers.InstanceStatusRunning,
		}
		modified := syncResourceStatus(res, inst, now)
		assert.True(t, modified)
		assert.Equal(t, "Running", res.Status["phase"])
	})

	t.Run("updates IP", func(t *testing.T) {
		res := &models.Resource{
			Spec:   models.JSONB{"host": map[string]interface{}{"ip": "10.0.1.1"}},
			Status: models.JSONB{"phase": "Running"},
		}
		inst := drivers.Instance{
			Name:      "test",
			Status:    drivers.InstanceStatusRunning,
			PrivateIP: "10.0.1.99",
		}
		modified := syncResourceStatus(res, inst, now)
		assert.True(t, modified)
		host := res.Spec["host"].(map[string]interface{})
		assert.Equal(t, "10.0.1.99", host["ip"])
	})

	t.Run("no change returns false", func(t *testing.T) {
		res := &models.Resource{
			Spec:   models.JSONB{"host": map[string]interface{}{"ip": "10.0.1.1"}},
			Status: models.JSONB{"phase": "Running"},
		}
		inst := drivers.Instance{
			Name:      "test",
			Status:    drivers.InstanceStatusRunning,
			PrivateIP: "10.0.1.1",
		}
		modified := syncResourceStatus(res, inst, now)
		assert.False(t, modified)
	})
}

func TestBuildResource(t *testing.T) {
	dc := &DiscoveryController{}
	now := time.Now().UTC()

	poolConfig := &models.Resource{
		Metadata: models.JSONB{
			"name":      "pool-config",
			"namespace": "pool-gpu",
		},
	}

	discovery := &discoveryConfig{
		Enabled:  true,
		Provider: "incus",
		Defaults: defaultsConfig{
			Kind: "IncusInstance",
			Labels: map[string]string{
				"pool": "gpu",
				"env":  "prod",
			},
			Spec: map[string]interface{}{
				"pricing": map[string]interface{}{
					"model":      "per_unit",
					"unit_price": 8,
				},
				"capacity": map[string]interface{}{
					"total":     1,
					"available": 1,
					"unit":      "instance",
				},
			},
		},
	}

	provider := &mockProvider{name: "incus"}

	inst := drivers.Instance{
		Name:      "gpu-node-01",
		Status:    drivers.InstanceStatusRunning,
		PrivateIP: "10.0.1.101",
		CPU:       8,
		MemoryMB:  32768,
	}

	res := dc.buildResource(inst, poolConfig, discovery, provider, now)

	assert.Equal(t, "v1", res.APIVersion)
	assert.Equal(t, "IncusInstance", res.Kind)
	assert.Equal(t, "gpu-node-01", res.Metadata["name"])
	assert.Equal(t, "pool-gpu", res.Metadata["namespace"])
	assert.Equal(t, "system", res.Metadata["owner"])

	labels := res.Metadata["labels"].(map[string]interface{})
	assert.Equal(t, "discovery", labels["managed-by"])
	assert.Equal(t, "incus", labels["provider"])
	assert.Equal(t, "gpu", labels["pool"])
	assert.Equal(t, "prod", labels["env"])

	assert.Equal(t, "incus", res.Spec["provider"])

	host := res.Spec["host"].(map[string]interface{})
	assert.Equal(t, "10.0.1.101", host["ip"])
	assert.Equal(t, 22, host["ssh_port"])

	hardware := res.Spec["hardware"].(map[string]interface{})
	assert.Equal(t, 8, hardware["cpu"])
	assert.Equal(t, 32768, hardware["memory_mb"])

	pricing := res.Spec["pricing"].(map[string]interface{})
	assert.Equal(t, "per_unit", pricing["model"])

	assert.Equal(t, "Running", res.Status["phase"])
	assert.NotEmpty(t, res.Status["discovered_at"])
}

func TestInferInstanceType(t *testing.T) {
	assert.Equal(t, "container", inferInstanceType(drivers.Instance{}))
	assert.Equal(t, "vm", inferInstanceType(drivers.Instance{
		Labels: map[string]string{"type": "vm"},
	}))
}
