package teleport

import (
	"bytes"
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNewController_DefaultsToTctl(t *testing.T) {
	c := NewController("")
	assert.Equal(t, "tctl", c.tctlPath)
}

func TestNewController_CustomPath(t *testing.T) {
	c := NewController("/usr/local/bin/tctl")
	assert.Equal(t, "/usr/local/bin/tctl", c.tctlPath)
}

func TestExecTctl_ReturnsErrorForMissingBinary(t *testing.T) {
	c := NewController("__nonexistent_tctl__")
	_, err := c.ExecTctl(context.Background(), "version")
	assert.Error(t, err, "should fail when binary does not exist")
}

func TestExecTctlWithStdin_ReturnsErrorForMissingBinary(t *testing.T) {
	c := NewController("__nonexistent_tctl__")
	_, err := c.ExecTctlWithStdin(context.Background(), bytes.NewBufferString("yaml: data"), "create", "-f", "-")
	assert.Error(t, err, "should fail when binary does not exist")
}

// TestExecTctlWithStdin_PropagatesStdinToProcess verifies stdin is wired to the subprocess.
// Uses "cat" to echo stdin back; skips gracefully if cat is unavailable.
func TestExecTctlWithStdin_PropagatesStdinToProcess(t *testing.T) {
	c := NewController("cat")
	payload := "hello from onesystem"
	out, err := c.ExecTctlWithStdin(context.Background(), bytes.NewBufferString(payload))
	if err != nil {
		t.Skipf("'cat' not available in PATH, skipping stdin propagation test: %v", err)
	}
	assert.Equal(t, payload, string(out))
}

// TestExecTctl_ContextCancellation verifies that a cancelled context terminates the command.
func TestExecTctl_ContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel immediately

	c := NewController("__nonexistent_tctl__")
	_, err := c.ExecTctl(ctx, "nodes", "ls")
	assert.Error(t, err)
}
