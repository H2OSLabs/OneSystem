package commands

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------- parseResourceRef ----------

func TestParseResourceRef(t *testing.T) {
	tests := []struct {
		name     string
		ref      string
		wantKind string
		wantName string
		wantNS   string
		wantErr  bool
	}{
		{
			name:     "simple kind/name",
			ref:      "bms/gpu-farm-01",
			wantKind: "bms",
			wantName: "gpu-farm-01",
			wantNS:   "",
			wantErr:  false,
		},
		{
			name:     "kind/name@namespace",
			ref:      "bms/gpu-farm-01@team-ops",
			wantKind: "bms",
			wantName: "gpu-farm-01",
			wantNS:   "team-ops",
			wantErr:  false,
		},
		{
			name:     "ecs/instance",
			ref:      "ecs/web-01",
			wantKind: "ecs",
			wantName: "web-01",
			wantNS:   "",
			wantErr:  false,
		},
		{
			name:    "empty ref",
			ref:     "",
			wantErr: true,
		},
		{
			name:    "no slash",
			ref:     "bms-gpu-farm-01",
			wantErr: true,
		},
		{
			name:    "empty kind",
			ref:     "/gpu-farm-01",
			wantErr: true,
		},
		{
			name:    "empty name",
			ref:     "bms/",
			wantErr: true,
		},
		{
			name:     "namespace with dots",
			ref:      "bms/gpu-01@team.ml.prod",
			wantKind: "bms",
			wantName: "gpu-01",
			wantNS:   "team.ml.prod",
			wantErr:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			kind, name, ns, err := parseResourceRef(tt.ref)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantKind, kind)
			assert.Equal(t, tt.wantName, name)
			assert.Equal(t, tt.wantNS, ns)
		})
	}
}

// ---------- NewAllocCommand ----------

func TestNewAllocCommand(t *testing.T) {
	cmd := NewAllocCommand()
	assert.Equal(t, "alloc", cmd.Use)
	assert.Contains(t, cmd.Aliases, "allocation")

	// Verify all subcommands are registered.
	subcommands := make(map[string]bool)
	for _, sub := range cmd.Commands() {
		subcommands[sub.Use] = true
	}

	expectedSubs := []string{"create", "list", "get <name>", "usage <name>", "release <name>", "approve <name>", "settle <name>", "dispute <name>"}
	for _, expected := range expectedSubs {
		assert.True(t, subcommands[expected], "missing subcommand: %s", expected)
	}
}

func TestAllocCreateCommand(t *testing.T) {
	cmd := newAllocCreateCommand()
	assert.Equal(t, "create", cmd.Use)

	// Check required flags.
	resourceFlag := cmd.Flag("resource")
	require.NotNil(t, resourceFlag)

	amountFlag := cmd.Flag("amount")
	require.NotNil(t, amountFlag)

	// Check optional flags.
	assert.NotNil(t, cmd.Flag("unit"))
	assert.NotNil(t, cmd.Flag("duration"))
	assert.NotNil(t, cmd.Flag("consumer"))
	assert.NotNil(t, cmd.Flag("purpose"))
}

func TestAllocListCommand(t *testing.T) {
	cmd := newAllocListCommand()
	assert.Equal(t, "list", cmd.Use)
	assert.NotNil(t, cmd.Flag("phase"))
	assert.NotNil(t, cmd.Flag("consumer"))
}

func TestAllocReleaseCommand(t *testing.T) {
	cmd := newAllocReleaseCommand()
	assert.Equal(t, "release <name>", cmd.Use)

	reasonFlag := cmd.Flag("reason")
	require.NotNil(t, reasonFlag)
	assert.Equal(t, "completed", reasonFlag.DefValue)
}

func TestAllocDisputeCommand(t *testing.T) {
	cmd := newAllocDisputeCommand()
	assert.Equal(t, "dispute <name>", cmd.Use)
	assert.NotNil(t, cmd.Flag("reason"))
}

func TestAllocUsageCommand(t *testing.T) {
	cmd := newAllocUsageCommand()
	assert.Equal(t, "usage <name>", cmd.Use)
	assert.NotNil(t, cmd.Flag("amount"))
}
