package commands

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewMoveCommand_Structure(t *testing.T) {
	cmd := NewMoveCommand()
	assert.Contains(t, cmd.Use, "move")
	assert.NotEmpty(t, cmd.Short)
	assert.NotEmpty(t, cmd.Long)

	toFlag := cmd.Flags().Lookup("to")
	require.NotNil(t, toFlag, "--to flag must exist")

	fromFlag := cmd.Flags().Lookup("from")
	require.NotNil(t, fromFlag, "--from flag must exist")
}

// TestMoveCommand_TooFewArgs verifies cobra arg count validation.
func TestMoveCommand_TooFewArgs(t *testing.T) {
	cmd := NewMoveCommand()
	cmd.SetArgs([]string{"Machine"}) // need 2 positional args
	err := cmd.Execute()
	assert.Error(t, err)
}

// TestMoveCommand_MissingToFlag verifies that the required --to flag is enforced.
func TestMoveCommand_MissingToFlag(t *testing.T) {
	cmd := NewMoveCommand()
	cmd.SetArgs([]string{"Machine", "gpu-node-1"}) // no --to
	err := cmd.Execute()
	assert.Error(t, err)
}

// TestMoveCommand_SuccessfulMove uses a mock HTTP server to validate the full command flow.
func TestMoveCommand_SuccessfulMove(t *testing.T) {
	var capturedBody map[string]string
	var capturedPath string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedPath = r.URL.Path
		json.NewDecoder(r.Body).Decode(&capturedBody)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"from_namespace": "user-alice",
			"to_namespace":   "team-ml",
		})
	}))
	defer server.Close()

	cfgFile, _ := os.CreateTemp("", "config-*.json")
	defer os.Remove(cfgFile.Name())
	cfgFile.WriteString(`{"current_context":"default","contexts":{"default":{"server":"` + server.URL + `","access_token":"test-token"}}}`)
	cfgFile.Close()
	t.Setenv("ONESYSTEM_CONFIG", cfgFile.Name())

	cmd := NewMoveCommand()
	cmd.SetArgs([]string{"Machine", "gpu-node-1", "--to", "team-ml"})
	err := cmd.Execute()
	require.NoError(t, err)

	assert.Equal(t, "/api/v1/machines/gpu-node-1/move", capturedPath)
	assert.Equal(t, "team-ml", capturedBody["to_namespace"])
}

// TestMoveCommand_FromFlag verifies that --from sets the from_namespace in the request body.
func TestMoveCommand_FromFlag(t *testing.T) {
	var capturedBody map[string]string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&capturedBody)
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"from_namespace": "team-old",
			"to_namespace":   "team-new",
		})
	}))
	defer server.Close()

	cfgFile, _ := os.CreateTemp("", "config-*.json")
	defer os.Remove(cfgFile.Name())
	cfgFile.WriteString(`{"current_context":"default","contexts":{"default":{"server":"` + server.URL + `","access_token":"test-token"}}}`)
	cfgFile.Close()
	t.Setenv("ONESYSTEM_CONFIG", cfgFile.Name())

	cmd := NewMoveCommand()
	cmd.SetArgs([]string{"Secret", "db-creds", "--to", "team-new", "--from", "team-old"})
	err := cmd.Execute()
	require.NoError(t, err)

	assert.Equal(t, "team-new", capturedBody["to_namespace"])
	assert.Equal(t, "team-old", capturedBody["from_namespace"])
}

// TestMoveCommand_ServerError verifies that a non-200 response surfaces as an error.
func TestMoveCommand_ServerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		w.Write([]byte(`{"error":"you need editor or admin role"}`))
	}))
	defer server.Close()

	cfgFile, _ := os.CreateTemp("", "config-*.json")
	defer os.Remove(cfgFile.Name())
	cfgFile.WriteString(`{"current_context":"default","contexts":{"default":{"server":"` + server.URL + `","access_token":"test-token"}}}`)
	cfgFile.Close()
	t.Setenv("ONESYSTEM_CONFIG", cfgFile.Name())

	cmd := NewMoveCommand()
	cmd.SetArgs([]string{"Machine", "gpu-node-1", "--to", "team-locked"})
	err := cmd.Execute()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "403")
}
