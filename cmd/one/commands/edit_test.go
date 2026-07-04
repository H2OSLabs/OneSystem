package commands

import (
	"os"
	"testing"

	"github.com/h2os/onesystem/pkg/cli"
	"github.com/stretchr/testify/mock"
)

func TestEditCommand_Local(t *testing.T) {
	called := false
	originalEditor := OpenEditor
	OpenEditor = func(path string) error {
		called = true
		return nil
	}
	defer func() { OpenEditor = originalEditor }()

	cmd := NewEditCommand()
	cmd.SetArgs([]string{"-f", "test.yaml"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Error("Editor not opened")
	}
}

func TestEditCommand_Server(t *testing.T) {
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

	mockRes := map[string]interface{}{
		"kind":     "Secret",
		"metadata": map[string]interface{}{"name": "s1"},
	}
	mockClient.On("GetResource", "secrets", "s1", "").Return(mockRes, nil)
	// Update is called only if content changes.

	// Mock Editor to modify file
	originalEditor := OpenEditor
	OpenEditor = func(path string) error {
		// Read file
		_, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		// Write modified content
		newContent := `kind: Secret
metadata:
  name: s1
stringData:
  foo: bar
`
		return os.WriteFile(path, []byte(newContent), 0600)
	}
	defer func() { OpenEditor = originalEditor }()

	mockClient.On("UpdateResource", "secrets", "s1", mock.Anything, "").Return(map[string]interface{}{}, nil)

	cmd := NewEditCommand()
	cmd.SetArgs([]string{"Secret", "s1"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	mockClient.AssertExpectations(t)
}
