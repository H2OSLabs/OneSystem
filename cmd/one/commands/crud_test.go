package commands

import (
	"fmt"
	"os"
	"testing"

	"github.com/h2os/onesystem/pkg/cli"
	"github.com/stretchr/testify/mock"
)

func TestApplyCommand(t *testing.T) {
	// Dummy config setup
	setupConfig(t)

	// Mock Client
	mockClient := new(cli.MockClient)
	originalFactory := ClientFactory
	ClientFactory = func(s, tok string) cli.ClientInterface { return mockClient }
	defer func() { ClientFactory = originalFactory }()

	// Temp file
	f, _ := os.CreateTemp("", "apply-*.yaml")
	defer os.Remove(f.Name())
	f.Write([]byte(`kind: Secret
metadata:
  name: test`))
	f.Close()

	// Expect Get (fail -> Create) or Get (success -> Update)
	// Let's test Create path
	// GetResource returns error or nil? API Client returns error if 404.
	// We need to check apply implementation.
	// It calls GetResource. If err, it assumes not found and calls Create.
	// Only if err mentions "404"? Need to check apply.go logic.
	// apply.go: "If err != nil { // Create }" - simple check.

	mockClient.On("GetResource", "secrets", "test", "").Return(nil, fmt.Errorf("not found"))
	mockClient.On("CreateResource", "secrets", mock.Anything, "").Return(map[string]interface{}{}, nil)

	cmd := NewApplyCommand()
	cmd.SetArgs([]string{"-f", f.Name()})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	mockClient.AssertExpectations(t)
}

func TestGetCommand(t *testing.T) {
	setupConfig(t)
	mockClient := new(cli.MockClient)
	originalFactory := ClientFactory
	ClientFactory = func(s, tok string) cli.ClientInterface { return mockClient }
	defer func() { ClientFactory = originalFactory }()

	mockClient.On("ListResources", "secrets", 1, 100, "").Return(map[string]interface{}{"data": []interface{}{}}, nil)

	cmd := NewGetCommand()
	cmd.SetArgs([]string{"Secret"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	mockClient.AssertExpectations(t)
}

func TestDeleteCommand(t *testing.T) {
	setupConfig(t)
	mockClient := new(cli.MockClient)
	originalFactory := ClientFactory
	ClientFactory = func(s, tok string) cli.ClientInterface { return mockClient }
	defer func() { ClientFactory = originalFactory }()

	mockClient.On("DeleteResource", "secrets", "test", "").Return(nil)

	cmd := NewDeleteCommand()
	cmd.SetArgs([]string{"Secret", "test"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	mockClient.AssertExpectations(t)
}

func setupConfig(t *testing.T) {
	configFile, _ := os.CreateTemp("", "config-*.json")
	t.Cleanup(func() { os.Remove(configFile.Name()) })
	configFile.Write([]byte(`{"current_context":"default","contexts":{"default":{"server":"http://test","access_token":"token"}}}`))
	configFile.Close()
	t.Setenv("ONESYSTEM_CONFIG", configFile.Name())
}
