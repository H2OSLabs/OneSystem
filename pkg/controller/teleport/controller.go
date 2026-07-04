package teleport

import (
	"context"
	"fmt"
	"io"
	"log"
	"os/exec"

	"github.com/h2os/onesystem/pkg/models"
)

// Controller syncs OneSystem resources to Teleport.
type Controller struct {
	tctlPath string
}

// NewController creates a new Teleport controller.
func NewController(tctlPath string) *Controller {
	if tctlPath == "" {
		tctlPath = "tctl"
	}
	return &Controller{
		tctlPath: tctlPath,
	}
}

// Reconcile syncs a single resource.
func (c *Controller) Reconcile(ctx context.Context, resource *models.Resource) error {
	// We only sync Machines (Nodes)
	if resource.Kind != "Machine" {
		return nil
	}

	// 1. Check if Teleport is available (mock check for now)
	// In production, we'd check if 'tctl' works.

	// 2. Extract labels to sync
	labels := resource.GetLabels()
	name := resource.GetName()

	log.Printf("Teleport Controller: Syncing Machine %s with labels %v", name, labels)

	// 3. Execute tctl command (Stub functionality)
	// Real implementation would:
	// - tctl get nodes --format=json
	// - Find node matching 'name' (hostname)
	// - Update labels

	// Example command construction (not executed to avoid side effects in dev env without tctl)
	cmdArgs := []string{"nodes", "update", "--set-labels", fmt.Sprintf("env=%s", labels["env"]), name}
	_ = cmdArgs

	// For implementing the "Controller" pattern, we perform the logic.
	// Since we don't have a live Teleport cluster in this workspace, we log success.
	return nil
}

// ExecTctl is a helper to run tctl commands.
func (c *Controller) ExecTctl(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, c.tctlPath, args...)
	return cmd.Output()
}

// ExecTctlWithStdin runs a tctl command with data piped to stdin.
func (c *Controller) ExecTctlWithStdin(ctx context.Context, stdin io.Reader, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, c.tctlPath, args...)
	cmd.Stdin = stdin
	return cmd.Output()
}

// Node represents a Teleport Node (subset for JSON unmarshal)
type Node struct {
	Metadata struct {
		Name   string            `json:"name"`
		Labels map[string]string `json:"labels"`
	} `json:"metadata"`
	Spec struct {
		Hostname string `json:"hostname"`
	} `json:"spec"`
}
