package commands

import (
	"os"
	"strings"
	"testing"

	"github.com/h2os/onesystem/pkg/cli"
	"github.com/stretchr/testify/mock"
)

func TestLabelCommand_LocalFile(t *testing.T) {
	// Create temp file
	content := []byte(`apiVersion: v1
kind: Secret
metadata:
  name: test
  labels:
    env: dev
`)
	tmpFile, err := os.CreateTemp("", "label-test-*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmpFile.Name())

	if _, err := tmpFile.Write(content); err != nil {
		t.Fatal(err)
	}
	tmpFile.Close()

	// Run command
	cmd := NewLabelCommand()
	// Set args: -f file key=val
	cmd.SetArgs([]string{"-f", tmpFile.Name(), "tier=backend", "env=prod"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("Command failed: %v", err)
	}

	// Verify content
	newContent, err := os.ReadFile(tmpFile.Name())
	if err != nil {
		t.Fatal(err)
	}

	strContent := string(newContent)
	if !contains(strContent, "tier: backend") {
		t.Errorf("Expected tier: backend, got:\n%s", strContent)
	}
	if !contains(strContent, "env: prod") {
		t.Errorf("Expected env: prod, got:\n%s", strContent)
	}
}

func TestLabelCommand_Server(t *testing.T) {
	// Mock config loading?
	// The command calls cli.LoadConfig(). This is hard to mock without refactoring cli.LoadConfig
	// or setting a custom config path environment variable pointing to a dummy config.

	// Create dummy config file
	configFile, err := os.CreateTemp("", "config-*.json")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(configFile.Name())

	configFile.Write([]byte(`{"current_context":"default","contexts":{"default":{"server":"http://test-server","access_token":"token"}}}`))
	configFile.Close()

	// Override config path env for test if pkg/cli supports it.
	// pkg/cli/config.go looks at $ONESYSTEM_CONFIG or defaults.
	t.Setenv("ONESYSTEM_CONFIG", configFile.Name())

	// Mock Client
	mockClient := new(cli.MockClient)
	originalFactory := ClientFactory
	ClientFactory = func(server, token string) cli.ClientInterface {
		return mockClient
	}
	defer func() { ClientFactory = originalFactory }()

	// Setup expectations
	mockResource := map[string]interface{}{
		"metadata": map[string]interface{}{
			"name": "my-secret",
			"labels": map[string]interface{}{
				"env": "dev",
			},
		},
	}
	mockClient.On("GetResource", "secrets", "my-secret", "").Return(mockResource, nil)
	mockClient.On("UpdateResource", "secrets", "my-secret", mock.Anything, "").Return(map[string]interface{}{}, nil)

	// Run command
	cmd := NewLabelCommand()
	cmd.SetArgs([]string{"secret", "my-secret", "env=prod", "tier=cache", "--overwrite"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("Command failed: %v", err)
	}

	mockClient.AssertExpectations(t)
}

func contains(s, substr string) bool {
	return strings.Contains(s, substr)
}
