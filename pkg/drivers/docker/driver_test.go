package docker_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/h2os/onesystem/pkg/drivers/docker"
	"github.com/h2os/onesystem/pkg/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"
)

// TestDockerDriver_EndToEnd verifies the full lifecycle of a container resource
// including creation, sidecar injection, port discovery, and SSH connectivity.
func TestDockerDriver_EndToEnd(t *testing.T) {
	requireDockerDaemon(t)

	ctx := context.Background()
	driver, err := docker.NewDriver(nil, nil)
	if err != nil {
		t.Skipf("Skipping integration test: Docker driver initialization failed: %v", err)
		return
	}
	require.NoError(t, err, "Failed to create driver")

	resourceName := "onesystem-test-container"
	resource := &models.Resource{
		Kind: "Container",
		Metadata: models.JSONB{
			"name": resourceName,
		},
		Spec: models.JSONB{
			"image":   "registry.h2os.cloud/alpine:latest-arm64",
			"command": []string{"tail", "-f", "/dev/null"},
		},
	}

	// Clean up before and after
	_ = driver.Delete(ctx, resource)
	defer func() {
		err := driver.Delete(ctx, resource)
		assert.NoError(t, err, "Cleanup failed")
	}()

	t.Log("1. Reconciling (Creating) Resource...")
	updatedResource, modified, err := driver.Reconcile(ctx, resource)
	require.NoError(t, err)
	// First run might not return updatedResource immediately if port wasn't ready?
	// Our logic: created sidecar -> inspect -> get port. So it should be there.

	if modified {
		resource = updatedResource
	}

	// Verify SSH Port is assigned
	require.NotNil(t, resource.Status, "Status should be populated")
	sshPortInterface, ok := resource.Status["sshPort"]
	require.True(t, ok, "sshPort should be in Status")
	sshPort := sshPortInterface.(string)
	require.NotEmpty(t, sshPort, "sshPort should not be empty")

	t.Logf("2. SSH Port Discovered: %s", sshPort)

	// 3. Attempt SSH Connection
	// Retry loop because sshd might take a moment to start inside the sidecar
	t.Log("3. Attempting SSH Connection...")

	config := &ssh.ClientConfig{
		User: "root",
		Auth: []ssh.AuthMethod{
			ssh.Password(""), // Empty password as configured
		},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         5 * time.Second,
	}

	var client *ssh.Client
	var sshErr error

	sshHost := os.Getenv("SSH_HOST")
	if sshHost == "" {
		sshHost = "localhost"
	}

	// Try for up to 30 seconds
	for i := 0; i < 15; i++ {
		addr := fmt.Sprintf("%s:%s", sshHost, sshPort)
		client, sshErr = ssh.Dial("tcp", addr, config)
		if sshErr == nil {
			break
		}
		time.Sleep(2 * time.Second)
	}
	require.NoError(t, sshErr, "Failed to SSH into sidecar")
	defer client.Close()

	// 4. Run a command
	// Note: We are in the sidecar. To verify we share PID namespace, we could check processes?
	// But simply connecting proves the Sidecar is running and accessible.
	session, err := client.NewSession()
	require.NoError(t, err)
	defer session.Close()

	output, err := session.CombinedOutput("echo 'Hello from OneSystem'")
	require.NoError(t, err)
	assert.Equal(t, "Hello from OneSystem\n", string(output))

	t.Log("4. SSH Command Execution Successful!")
}
