package incus

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/h2os/onesystem/pkg/drivers"
	"github.com/stretchr/testify/assert"
)

// TestRemoteIncusIntegration is a manual integration test.
// Run with: go test -v -tags=integration ./pkg/drivers/incus/remote_test.go
func TestRemoteIncusIntegration(t *testing.T) {
	// 1. Setup
	host := "https://180.152.69.194:8443"
	certFile := "../../../client.crt" // Relative path from pkg/drivers/incus
	keyFile := "../../../client.key"

	// Check if certs exist
	if _, err := os.Stat(certFile); os.IsNotExist(err) {
		t.Skip("client.crt not found, skipping integration test")
	}

	absCert, _ := filepath.Abs(certFile)
	fmt.Printf("Reading cert from: %s\n", absCert)
	content, _ := os.ReadFile(certFile)
	fmt.Printf("Cert content length: %d\n", len(content))
	if len(content) > 0 {
		fmt.Printf("Cert start: %s\n", string(content)[:20])
	}

	fmt.Printf("Connecting to %s...\n", host)
	p, err := NewIncusProvider(host, certFile, keyFile)
	if err != nil {
		t.Fatalf("Failed to create provider: %v", err)
	}

	ctx := context.Background()

	// 2. Create Instance
	req := drivers.CreateRequest{
		Name:     "test-integration-vm",
		Image:    "ubuntu:22.04", // Official Cloud Image
		Flavor:   "default",
		UserData: "#cloud-config\npackage_update: true\n",
		Labels: map[string]string{
			"type": "container", // Use container for speed
		},
	}

	// Add SSH Key if available
	pubKey, _ := os.ReadFile("../../../test_id_rsa.pub")
	if len(pubKey) > 0 {
		req.SSHKey = string(pubKey)
	}

	fmt.Println("Creating instance...")
	inst, err := p.CreateInstance(ctx, req)
	if err != nil {
		t.Fatalf("CreateInstance failed: %v", err)
	}

	assert.Equal(t, "test-integration-vm", inst.Name)
	assert.Equal(t, drivers.InstanceStatusRunning, inst.Status)
	fmt.Printf("Instance Created: %s (IP: %s)\n", inst.Name, inst.PrivateIP)

	// 3. Verify List
	fmt.Println("Listing instances...")
	list, err := p.ListInstances(ctx)
	if err != nil {
		t.Errorf("ListInstances failed: %v", err)
	}
	found := false
	for _, i := range list {
		if i.Name == "test-integration-vm" {
			found = true
			break
		}
	}
	assert.True(t, found, "Created instance not found in list")

	// 4. Cleanup (Optional, keep it for user to inspect)
	// err = p.DeleteInstance(ctx, inst.Name)
	// assert.NoError(t, err)
}
