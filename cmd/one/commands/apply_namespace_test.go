package commands

import (
	"fmt"
	"os"
	"testing"

	"github.com/h2os/onesystem/pkg/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// ─── getNamespaceLabel ────────────────────────────────────────────────────────

func TestGetNamespaceLabel_FlagTakesPriority(t *testing.T) {
	resource := map[string]interface{}{
		"metadata": map[string]interface{}{"namespace": "from-yaml"},
	}
	label := getNamespaceLabel(resource, "from-flag")
	assert.Equal(t, " (namespace: from-flag)", label)
}

func TestGetNamespaceLabel_MetadataNamespaceWhenNoFlag(t *testing.T) {
	resource := map[string]interface{}{
		"metadata": map[string]interface{}{"namespace": "team-a"},
	}
	label := getNamespaceLabel(resource, "")
	assert.Equal(t, " (namespace: team-a)", label)
}

func TestGetNamespaceLabel_EmptyWhenBothAbsent(t *testing.T) {
	resource := map[string]interface{}{
		"metadata": map[string]interface{}{},
	}
	label := getNamespaceLabel(resource, "")
	assert.Equal(t, "", label)
}

func TestGetNamespaceLabel_EmptyWhenNoMetadata(t *testing.T) {
	resource := map[string]interface{}{}
	label := getNamespaceLabel(resource, "")
	assert.Equal(t, "", label)
}

// ─── applyFile namespace injection ───────────────────────────────────────────

// TestApplyFile_NamespaceFlagOverridesYAML verifies that the -n flag value is
// injected into metadata.namespace, replacing any value already present in YAML.
func TestApplyFile_NamespaceFlagOverridesYAML(t *testing.T) {
	mockClient := new(cli.MockClient)

	f, err := os.CreateTemp("", "apply-ns-*.yaml")
	require.NoError(t, err)
	defer os.Remove(f.Name())
	_, err = f.WriteString("kind: Config\nmetadata:\n  name: my-config\n  namespace: from-yaml\nspec:\n  key: value\n")
	require.NoError(t, err)
	f.Close()

	mockClient.On("GetResource", "configs", "my-config", "team-x").Return(nil, fmt.Errorf("not found"))

	var capturedResource map[string]interface{}
	mockClient.On("CreateResource", "configs", mock.MatchedBy(func(r map[string]interface{}) bool {
		capturedResource = r
		return true
	}), "team-x").Return(map[string]interface{}{}, nil)

	err = applyFile(mockClient, f.Name(), "team-x")
	require.NoError(t, err)

	meta, ok := capturedResource["metadata"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "team-x", meta["namespace"], "flag namespace should override YAML")
	mockClient.AssertExpectations(t)
}

// TestApplyFile_YAMLNamespacePreservedWhenNoFlag verifies that when no -n flag is
// provided, the namespace declared in YAML is kept unchanged.
func TestApplyFile_YAMLNamespacePreservedWhenNoFlag(t *testing.T) {
	mockClient := new(cli.MockClient)

	f, err := os.CreateTemp("", "apply-ns-*.yaml")
	require.NoError(t, err)
	defer os.Remove(f.Name())
	_, err = f.WriteString("kind: Config\nmetadata:\n  name: my-config\n  namespace: from-yaml\nspec: {}\n")
	require.NoError(t, err)
	f.Close()

	mockClient.On("GetResource", "configs", "my-config", "from-yaml").Return(nil, fmt.Errorf("not found"))

	var capturedResource map[string]interface{}
	mockClient.On("CreateResource", "configs", mock.MatchedBy(func(r map[string]interface{}) bool {
		capturedResource = r
		return true
	}), "from-yaml").Return(map[string]interface{}{}, nil)

	err = applyFile(mockClient, f.Name(), "")
	require.NoError(t, err)

	meta, ok := capturedResource["metadata"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "from-yaml", meta["namespace"])
	mockClient.AssertExpectations(t)
}

// TestApplyFile_UpdatePath_NamespaceInjected verifies that when the resource already
// exists (GetResource succeeds), the update path also receives the injected namespace.
func TestApplyFile_UpdatePath_NamespaceInjected(t *testing.T) {
	mockClient := new(cli.MockClient)

	f, err := os.CreateTemp("", "apply-ns-*.yaml")
	require.NoError(t, err)
	defer os.Remove(f.Name())
	_, err = f.WriteString("kind: Config\nmetadata:\n  name: existing\nspec:\n  k: v\n")
	require.NoError(t, err)
	f.Close()

	existingResource := map[string]interface{}{
		"kind":     "Config",
		"metadata": map[string]interface{}{"name": "existing"},
	}
	mockClient.On("GetResource", "configs", "existing", "team-infra").Return(existingResource, nil)

	var capturedResource map[string]interface{}
	mockClient.On("UpdateResource", "configs", "existing", mock.MatchedBy(func(r map[string]interface{}) bool {
		capturedResource = r
		return true
	}), "team-infra").Return(map[string]interface{}{}, nil)

	err = applyFile(mockClient, f.Name(), "team-infra")
	require.NoError(t, err)

	meta, ok := capturedResource["metadata"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "team-infra", meta["namespace"])
	mockClient.AssertExpectations(t)
}

// ─── apply command with -n flag ───────────────────────────────────────────────

// TestApplyCommand_NamespaceFlagInjectsNamespace tests the complete apply command
// with -n flag, verifying the namespace is propagated to the API call.
func TestApplyCommand_NamespaceFlagInjectsNamespace(t *testing.T) {
	setupConfig(t)

	mockClient := new(cli.MockClient)
	originalFactory := ClientFactory
	ClientFactory = func(s, tok string) cli.ClientInterface { return mockClient }
	defer func() { ClientFactory = originalFactory }()

	f, err := os.CreateTemp("", "apply-ns-*.yaml")
	require.NoError(t, err)
	defer os.Remove(f.Name())
	_, err = f.WriteString("kind: Config\nmetadata:\n  name: my-config\nspec:\n  key: value\n")
	require.NoError(t, err)
	f.Close()

	var capturedResource map[string]interface{}
	mockClient.On("GetResource", "configs", "my-config", "team-infra").Return(nil, fmt.Errorf("not found"))
	mockClient.On("CreateResource", "configs", mock.MatchedBy(func(r map[string]interface{}) bool {
		capturedResource = r
		return true
	}), "team-infra").Return(map[string]interface{}{}, nil)

	cmd := NewApplyCommand()
	cmd.SetArgs([]string{"-f", f.Name(), "-n", "team-infra"})
	err = cmd.Execute()
	require.NoError(t, err)

	meta, ok := capturedResource["metadata"].(map[string]interface{})
	require.True(t, ok, "metadata should be a map")
	assert.Equal(t, "team-infra", meta["namespace"])
	mockClient.AssertExpectations(t)
}

// TestApplyCommand_NoNamespaceFlag verifies that without -n, namespace from YAML
// is preserved and passed to the server.
func TestApplyCommand_NoNamespaceFlag(t *testing.T) {
	setupConfig(t)

	mockClient := new(cli.MockClient)
	originalFactory := ClientFactory
	ClientFactory = func(s, tok string) cli.ClientInterface { return mockClient }
	defer func() { ClientFactory = originalFactory }()

	f, err := os.CreateTemp("", "apply-ns-*.yaml")
	require.NoError(t, err)
	defer os.Remove(f.Name())
	_, err = f.WriteString("kind: Config\nmetadata:\n  name: ns-test\n  namespace: from-yaml\nspec: {}\n")
	require.NoError(t, err)
	f.Close()

	var capturedResource map[string]interface{}
	mockClient.On("GetResource", "configs", "ns-test", "from-yaml").Return(nil, fmt.Errorf("not found"))
	mockClient.On("CreateResource", "configs", mock.MatchedBy(func(r map[string]interface{}) bool {
		capturedResource = r
		return true
	}), "from-yaml").Return(map[string]interface{}{}, nil)

	cmd := NewApplyCommand()
	cmd.SetArgs([]string{"-f", f.Name()})
	err = cmd.Execute()
	require.NoError(t, err)

	meta, ok := capturedResource["metadata"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "from-yaml", meta["namespace"])
	mockClient.AssertExpectations(t)
}
