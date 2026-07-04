package extension

import (
	"context"
	"testing"

	"github.com/h2os/onesystem/pkg/eventbus"
	"github.com/h2os/onesystem/pkg/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ─── isIncusKind ─────────────────────────────────────────────────────────────

func TestIsIncusKind(t *testing.T) {
	tests := []struct {
		kind     string
		expected bool
	}{
		{"VM", true},
		{"Container", true},
		{"IncusInstance", true},
		{"Machine", false},
		{"BareMetalServer", false},
		{"Secret", false},
		{"Config", false},
		{"", false},
	}

	for _, tt := range tests {
		t.Run(tt.kind, func(t *testing.T) {
			assert.Equal(t, tt.expected, isIncusKind(tt.kind))
		})
	}
}

// ─── Register ────────────────────────────────────────────────────────────────

// TestIncusAdapter_Register verifies that all event subscriptions are wired without error.
// provider=nil is safe here because Register only calls bus.Subscribe.
func TestIncusAdapter_Register(t *testing.T) {
	bus := eventbus.NewMemoryBus()
	defer bus.Close()

	adapter := &IncusAdapter{bus: bus, provider: nil}
	err := adapter.Register()
	require.NoError(t, err)
}

// ─── Event filtering ─────────────────────────────────────────────────────────

// TestIncusAdapter_IgnoresNonIncusKinds verifies that resources whose kind is not
// VM/Container/IncusInstance are silently dropped before touching the provider.
func TestIncusAdapter_IgnoresNonIncusKinds(t *testing.T) {
	bus := eventbus.NewMemoryBus()
	defer bus.Close()

	// provider=nil would panic if called; the test verifies it is never called.
	adapter := &IncusAdapter{bus: bus, provider: nil}
	ctx := context.Background()

	for _, kind := range []string{"Secret", "Config", "BareMetalServer", "Machine"} {
		resource := &models.Resource{
			Kind: kind,
			Metadata: map[string]interface{}{
				"name":      "resource-1",
				"namespace": "default",
			},
		}
		assert.NoError(t, adapter.onResourceCreated(ctx, resource), "kind=%s", kind)
		assert.NoError(t, adapter.onResourceUpdated(ctx, resource), "kind=%s", kind)
		assert.NoError(t, adapter.onResourceDeleted(ctx, resource), "kind=%s", kind)
	}
}

// TestIncusAdapter_IgnoresNonResourceEvents verifies that non-*models.Resource payloads
// are silently discarded (type assertion guard).
func TestIncusAdapter_IgnoresNonResourceEvents(t *testing.T) {
	bus := eventbus.NewMemoryBus()
	defer bus.Close()

	adapter := &IncusAdapter{bus: bus, provider: nil}
	ctx := context.Background()

	assert.NoError(t, adapter.onResourceCreated(ctx, "not a resource"))
	assert.NoError(t, adapter.onResourceCreated(ctx, 42))
	assert.NoError(t, adapter.onResourceCreated(ctx, nil))
	assert.NoError(t, adapter.onResourceDeleted(ctx, "not a resource"))
	assert.NoError(t, adapter.onResourceUpdated(ctx, "not a resource"))
}

// TestIncusAdapter_NamespaceMemberEventIsNoOp verifies that the namespace member event
// handler logs and returns nil (Incus OSS uses label-based isolation, not user ACLs).
func TestIncusAdapter_NamespaceMemberEventIsNoOp(t *testing.T) {
	bus := eventbus.NewMemoryBus()
	defer bus.Close()

	adapter := &IncusAdapter{bus: bus, provider: nil}
	ctx := context.Background()

	member := &models.NamespaceMember{
		Namespace: "team-a",
		UserID:    "alice",
		Role:      models.NamespaceRoleEditor,
	}
	err := adapter.onNamespaceMemberAdded(ctx, member)
	assert.NoError(t, err)
}

// TestIncusAdapter_NamespaceMemberEventIgnoresWrongType verifies the type guard.
func TestIncusAdapter_NamespaceMemberEventIgnoresWrongType(t *testing.T) {
	bus := eventbus.NewMemoryBus()
	defer bus.Close()

	adapter := &IncusAdapter{bus: bus, provider: nil}
	ctx := context.Background()

	err := adapter.onNamespaceMemberAdded(ctx, "wrong type")
	assert.NoError(t, err)
}

// ─── Integration: publish → receive ──────────────────────────────────────────

// TestIncusAdapter_RegisterAndPublishNonIncus verifies the end-to-end path:
// Register subscribes; publishing a non-Incus resource event reaches the handler
// but is silently dropped (no provider call).
func TestIncusAdapter_RegisterAndPublishNonIncus(t *testing.T) {
	bus := eventbus.NewMemoryBus()
	defer bus.Close()

	adapter := &IncusAdapter{bus: bus, provider: nil}
	require.NoError(t, adapter.Register())

	resource := &models.Resource{
		Kind: "Config",
		Metadata: map[string]interface{}{
			"name":      "cfg-1",
			"namespace": "default",
		},
		Spec: map[string]interface{}{},
	}

	// Should not panic or error
	err := bus.Publish(context.Background(), "resource.created", resource)
	assert.NoError(t, err)
}
