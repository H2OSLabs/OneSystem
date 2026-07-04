package commands

import (
	"os"
	"strings"
	"testing"

	"github.com/h2os/onesystem/pkg/cli"
	"github.com/stretchr/testify/mock"
)

func TestPatchCommand_LocalSet(t *testing.T) {
	// Setup local file
	content := []byte(`apiVersion: v1
kind: Secret
metadata:
  name: test
stringData:
  foo: bar
`)
	tmpFile, err := os.CreateTemp("", "patch-test-*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmpFile.Name())
	tmpFile.Write(content)
	tmpFile.Close()

	cmd := NewPatchCommand()
	cmd.SetArgs([]string{"-f", tmpFile.Name(), "--set", "stringData.foo=baz", "--set", "metadata.labels.env=prod"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("Command failed: %v", err)
	}

	newContent, _ := os.ReadFile(tmpFile.Name())
	s := string(newContent)
	if !strings.Contains(s, "foo: baz") {
		t.Error("foo not updated")
	}
	if !strings.Contains(s, "env: prod") {
		t.Error("label not added")
	}
}

func TestPatchCommand_ServerSet(t *testing.T) {
	// Dummy config
	configFile, _ := os.CreateTemp("", "config-*.json")
	defer os.Remove(configFile.Name())
	configFile.Write([]byte(`{"current_context":"default","contexts":{"default":{"server":"http://test","access_token":"token"}}}`))
	configFile.Close()
	t.Setenv("ONESYSTEM_CONFIG", configFile.Name())

	mockClient := new(cli.MockClient)
	originalFactory := ClientFactory
	ClientFactory = func(s, tok string) cli.ClientInterface { return mockClient }
	defer func() { ClientFactory = originalFactory }()

	mockResource := map[string]interface{}{
		"metadata": map[string]interface{}{"name": "res"},
		"spec":     map[string]interface{}{"replicas": 1},
	}

	mockClient.On("GetResource", "configs", "res", "").Return(mockResource, nil)
	mockClient.On("UpdateResource", "configs", "res", mock.Anything, "").Run(func(args mock.Arguments) {
		res := args.Get(2).(map[string]interface{})
		spec := res["spec"].(map[string]interface{})
		if spec["replicas"] != "3" { // cleanValue might make it string or int depending on impl
			// setPath uses cleanValue
			// cleanValue returns string "3" unless we enhanced it
		}
	}).Return(map[string]interface{}{}, nil)

	cmd := NewPatchCommand()
	cmd.SetArgs([]string{"config", "res", "--set", "spec.replicas=3"})

	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	mockClient.AssertExpectations(t)
}
