package extension

import (
	"context"
	"testing"

	tpcontroller "github.com/h2os/onesystem/pkg/controller/teleport"
	"github.com/h2os/onesystem/pkg/eventbus"
	"github.com/h2os/onesystem/pkg/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ─── Pure helpers ─────────────────────────────────────────────────────────────

func TestTeleportRoleName(t *testing.T) {
	tests := []struct {
		namespace string
		role      string
		expected  string
	}{
		{"team-a", "viewer", "onesystem-team-a-viewer"},
		{"project-backend", "editor", "onesystem-project-backend-editor"},
		{"ops", "admin", "onesystem-ops-admin"},
		{"default", "viewer", "onesystem-default-viewer"},
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			assert.Equal(t, tt.expected, teleportRoleName(tt.namespace, tt.role))
		})
	}
}

func TestParseUserRoles_SingleObject(t *testing.T) {
	data := []byte(`{"spec":{"roles":["access","auditor"]}}`)
	roles := parseUserRoles(data)
	assert.Equal(t, []string{"access", "auditor"}, roles)
}

func TestParseUserRoles_Array(t *testing.T) {
	// tctl returns an array; we should pick the first element
	data := []byte(`[{"spec":{"roles":["access","editor"]}},{"spec":{"roles":["admin"]}}]`)
	roles := parseUserRoles(data)
	assert.Equal(t, []string{"access", "editor"}, roles)
}

func TestParseUserRoles_InvalidJSON(t *testing.T) {
	roles := parseUserRoles([]byte(`not json at all`))
	assert.Nil(t, roles)
}

func TestParseUserRoles_EmptySpec(t *testing.T) {
	roles := parseUserRoles([]byte(`{"spec":{}}`))
	assert.Empty(t, roles)
}

func TestParseUserRoles_EmptyArray(t *testing.T) {
	roles := parseUserRoles([]byte(`[]`))
	assert.Empty(t, roles)
}

func TestRemoveRole(t *testing.T) {
	tests := []struct {
		name     string
		roles    []string
		target   string
		expected []string
	}{
		{
			name:     "removes middle element",
			roles:    []string{"a", "b", "c"},
			target:   "b",
			expected: []string{"a", "c"},
		},
		{
			name:     "target not present - unchanged",
			roles:    []string{"a", "b", "c"},
			target:   "d",
			expected: []string{"a", "b", "c"},
		},
		{
			name:     "removes only element",
			roles:    []string{"only"},
			target:   "only",
			expected: []string{},
		},
		{
			name:     "empty input - no-op",
			roles:    []string{},
			target:   "x",
			expected: []string{},
		},
		{
			name:     "removes first element",
			roles:    []string{"x", "y", "z"},
			target:   "x",
			expected: []string{"y", "z"},
		},
		{
			name:     "removes last element",
			roles:    []string{"x", "y", "z"},
			target:   "z",
			expected: []string{"x", "y"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := removeRole(tt.roles, tt.target)
			assert.Equal(t, len(tt.expected), len(result))
			assert.Equal(t, tt.expected, result)
		})
	}
}

// ─── Constructor & Register ───────────────────────────────────────────────────

func TestNewTeleportAdapter_NotNil(t *testing.T) {
	bus := eventbus.NewMemoryBus()
	defer bus.Close()
	ctrl := tpcontroller.NewController("tctl")

	adapter := NewTeleportAdapter(bus, ctrl)
	assert.NotNil(t, adapter)
}

func TestTeleportAdapter_Register(t *testing.T) {
	bus := eventbus.NewMemoryBus()
	defer bus.Close()
	ctrl := tpcontroller.NewController("__nonexistent_tctl__")

	adapter := NewTeleportAdapter(bus, ctrl)
	err := adapter.Register()
	require.NoError(t, err)
}

// ─── Event filtering ─────────────────────────────────────────────────────────

// TestTeleportAdapter_IgnoresResourcesWithoutTeleportLabel verifies that resources
// lacking the "teleport=true" label in metadata are silently dropped.
func TestTeleportAdapter_IgnoresResourcesWithoutTeleportLabel(t *testing.T) {
	bus := eventbus.NewMemoryBus()
	defer bus.Close()
	ctrl := tpcontroller.NewController("__nonexistent_tctl__")
	adapter := NewTeleportAdapter(bus, ctrl)
	ctx := context.Background()

	resource := &models.Resource{
		Kind: "VM",
		Metadata: map[string]interface{}{
			"name":      "my-vm",
			"namespace": "default",
			// No "teleport" label
		},
	}

	assert.NoError(t, adapter.onResourceCreated(ctx, resource))
	assert.NoError(t, adapter.onResourceDeleted(ctx, resource))
}

// TestTeleportAdapter_IgnoresNonMachineKinds verifies that teleport-labelled resources
// of unsupported kinds (not VM or BareMetalServer) are dropped.
func TestTeleportAdapter_IgnoresNonMachineKinds(t *testing.T) {
	bus := eventbus.NewMemoryBus()
	defer bus.Close()
	ctrl := tpcontroller.NewController("__nonexistent_tctl__")
	adapter := NewTeleportAdapter(bus, ctrl)
	ctx := context.Background()

	for _, kind := range []string{"Secret", "Config", "Container"} {
		resource := &models.Resource{
			Kind: kind,
			Metadata: map[string]interface{}{
				"name":   "resource-1",
				"labels": map[string]interface{}{"teleport": "true"},
			},
		}
		assert.NoError(t, adapter.onResourceCreated(ctx, resource), "kind=%s", kind)
		assert.NoError(t, adapter.onResourceDeleted(ctx, resource), "kind=%s", kind)
	}
}

// TestTeleportAdapter_IgnoresNonResourceEvents verifies the type guard in event handlers.
func TestTeleportAdapter_IgnoresNonResourceEvents(t *testing.T) {
	bus := eventbus.NewMemoryBus()
	defer bus.Close()
	ctrl := tpcontroller.NewController("__nonexistent_tctl__")
	adapter := NewTeleportAdapter(bus, ctrl)
	ctx := context.Background()

	assert.NoError(t, adapter.onResourceCreated(ctx, "wrong type"))
	assert.NoError(t, adapter.onResourceDeleted(ctx, 42))
	assert.NoError(t, adapter.onNamespaceMemberAdded(ctx, "wrong"))
	assert.NoError(t, adapter.onNamespaceMemberRemoved(ctx, nil))
}

// TestTeleportAdapter_MemberRemovedIgnoresUnknownUser verifies that when the tctl
// binary is unavailable (user not in Teleport), the handler returns nil (no-op).
func TestTeleportAdapter_MemberRemovedIgnoresUnknownUser(t *testing.T) {
	bus := eventbus.NewMemoryBus()
	defer bus.Close()
	ctrl := tpcontroller.NewController("__nonexistent_tctl__")
	adapter := NewTeleportAdapter(bus, ctrl)
	ctx := context.Background()

	member := &models.NamespaceMember{
		Namespace: "team-x",
		UserID:    "alice",
		Role:      models.NamespaceRoleViewer,
	}

	// tctl fails (binary not found), adapter treats it as "user not in Teleport" → nil
	err := adapter.onNamespaceMemberRemoved(ctx, member)
	assert.NoError(t, err)
}

// TestTeleportAdapter_DeletedNodeFailureIsNonFatal verifies that a failed tctl node rm
// does not propagate as an error (graceful degradation).
func TestTeleportAdapter_DeletedNodeFailureIsNonFatal(t *testing.T) {
	bus := eventbus.NewMemoryBus()
	defer bus.Close()
	ctrl := tpcontroller.NewController("__nonexistent_tctl__")
	adapter := NewTeleportAdapter(bus, ctrl)
	ctx := context.Background()

	resource := &models.Resource{
		Kind: "VM",
		Metadata: map[string]interface{}{
			"name":   "my-vm",
			"labels": map[string]interface{}{"teleport": "true"},
		},
	}

	// tctl fails, but onResourceDeleted logs and returns nil
	err := adapter.onResourceDeleted(ctx, resource)
	assert.NoError(t, err)
}

// TestTeleportAdapter_RegisterAndPublish verifies the end-to-end event routing
// via a real MemoryBus.
func TestTeleportAdapter_RegisterAndPublish(t *testing.T) {
	bus := eventbus.NewMemoryBus()
	defer bus.Close()
	ctrl := tpcontroller.NewController("__nonexistent_tctl__")
	adapter := NewTeleportAdapter(bus, ctrl)
	require.NoError(t, adapter.Register())

	// Publish a non-teleport resource — should be silently ignored
	resource := &models.Resource{
		Kind: "Config",
		Metadata: map[string]interface{}{
			"name":      "cfg",
			"namespace": "default",
		},
	}
	err := bus.Publish(context.Background(), "resource.created", resource)
	assert.NoError(t, err)
}
