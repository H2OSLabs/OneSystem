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

// ─── Structure tests (no HTTP needed) ─────────────────────────────────────

func TestNewNamespaceCommand_Structure(t *testing.T) {
	cmd := NewNamespaceCommand()
	assert.NotEmpty(t, cmd.Use)
	assert.NotEmpty(t, cmd.Short)

	subNames := map[string]bool{}
	for _, sub := range cmd.Commands() {
		subNames[sub.Name()] = true
	}
	for _, expected := range []string{"create", "list", "get", "delete", "add-member", "remove-member", "use"} {
		assert.True(t, subNames[expected], "subcommand %s must exist", expected)
	}
}

func TestNsCreateCommand_TooFewArgs(t *testing.T) {
	cmd := NewNamespaceCommand()
	cmd.SetArgs([]string{"create"}) // missing name
	err := cmd.Execute()
	assert.Error(t, err)
}

func TestNsAddMemberCommand_TooFewArgs(t *testing.T) {
	cmd := NewNamespaceCommand()
	cmd.SetArgs([]string{"add-member", "team-x"}) // missing user-id
	err := cmd.Execute()
	assert.Error(t, err)
}

func TestNsRemoveMemberCommand_TooFewArgs(t *testing.T) {
	cmd := NewNamespaceCommand()
	cmd.SetArgs([]string{"remove-member", "team-x"}) // missing user-id
	err := cmd.Execute()
	assert.Error(t, err)
}

// ─── HTTP flow tests ───────────────────────────────────────────────────────

// nsCfgFile writes a JSON config file pointing at server URL and returns its path.
func nsCfgFile(t *testing.T, serverURL string) {
	t.Helper()
	f, err := os.CreateTemp("", "ns-config-*.json")
	require.NoError(t, err)
	t.Cleanup(func() { os.Remove(f.Name()) })
	f.WriteString(`{"current_context":"default","contexts":{"default":{"server":"` + serverURL + `","access_token":"test-token"}}}`)
	f.Close()
	t.Setenv("ONESYSTEM_CONFIG", f.Name())
}

func TestNsCreate_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/api/v1/namespaces", r.URL.Path)
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]interface{}{"name": "team-alpha", "owner": "alice"})
	}))
	defer server.Close()
	nsCfgFile(t, server.URL)

	cmd := NewNamespaceCommand()
	cmd.SetArgs([]string{"create", "team-alpha"})
	require.NoError(t, cmd.Execute())
}

func TestNsCreate_ServerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		w.Write([]byte(`{"error":"namespace already exists"}`))
	}))
	defer server.Close()
	nsCfgFile(t, server.URL)

	cmd := NewNamespaceCommand()
	cmd.SetArgs([]string{"create", "duplicate-ns"})
	err := cmd.Execute()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "409")
}

func TestNsList_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/api/v1/namespaces", r.URL.Path)
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"items": []map[string]interface{}{
				{"name": "team-alpha", "owner": "alice", "members": []interface{}{}},
				{"name": "team-beta", "owner": "bob", "members": []interface{}{}},
			},
		})
	}))
	defer server.Close()
	nsCfgFile(t, server.URL)

	cmd := NewNamespaceCommand()
	cmd.SetArgs([]string{"list"})
	require.NoError(t, cmd.Execute())
}

func TestNsList_Empty(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]interface{}{"items": []interface{}{}})
	}))
	defer server.Close()
	nsCfgFile(t, server.URL)

	cmd := NewNamespaceCommand()
	cmd.SetArgs([]string{"list"})
	require.NoError(t, cmd.Execute())
}

func TestNsGet_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/v1/namespaces/team-alpha", r.URL.Path)
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"name":  "team-alpha",
			"owner": "alice",
			"members": []map[string]interface{}{
				{"user_id": "alice", "role": "admin"},
				{"user_id": "bob", "role": "viewer"},
			},
		})
	}))
	defer server.Close()
	nsCfgFile(t, server.URL)

	cmd := NewNamespaceCommand()
	cmd.SetArgs([]string{"get", "team-alpha"})
	require.NoError(t, cmd.Execute())
}

func TestNsGet_NotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(`{"error":"not found"}`))
	}))
	defer server.Close()
	nsCfgFile(t, server.URL)

	cmd := NewNamespaceCommand()
	cmd.SetArgs([]string{"get", "nope"})
	err := cmd.Execute()
	assert.Error(t, err)
}

func TestNsAddMember_Success(t *testing.T) {
	var capturedBody map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/v1/namespaces/team-alpha/members", r.URL.Path)
		json.NewDecoder(r.Body).Decode(&capturedBody)
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"namespace": "team-alpha", "user_id": "bob", "role": "editor",
		})
	}))
	defer server.Close()
	nsCfgFile(t, server.URL)

	cmd := NewNamespaceCommand()
	cmd.SetArgs([]string{"add-member", "team-alpha", "bob", "--role", "editor"})
	require.NoError(t, cmd.Execute())
	assert.Equal(t, "bob", capturedBody["user_id"])
	assert.Equal(t, "editor", capturedBody["role"])
}

func TestNsAddMember_DefaultRole(t *testing.T) {
	var capturedBody map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&capturedBody)
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]interface{}{})
	}))
	defer server.Close()
	nsCfgFile(t, server.URL)

	cmd := NewNamespaceCommand()
	cmd.SetArgs([]string{"add-member", "team-alpha", "carol"}) // no --role → defaults to viewer
	require.NoError(t, cmd.Execute())
	assert.Equal(t, "viewer", capturedBody["role"])
}

func TestNsAddMember_ServerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		w.Write([]byte(`{"error":"not admin"}`))
	}))
	defer server.Close()
	nsCfgFile(t, server.URL)

	cmd := NewNamespaceCommand()
	cmd.SetArgs([]string{"add-member", "team-alpha", "eve"})
	err := cmd.Execute()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "403")
}

func TestNsRemoveMember_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodDelete, r.Method)
		assert.Equal(t, "/api/v1/namespaces/team-alpha/members/bob", r.URL.Path)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	nsCfgFile(t, server.URL)

	cmd := NewNamespaceCommand()
	cmd.SetArgs([]string{"remove-member", "team-alpha", "bob"})
	require.NoError(t, cmd.Execute())
}

func TestNsRemoveMember_NotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(`{"error":"member not found"}`))
	}))
	defer server.Close()
	nsCfgFile(t, server.URL)

	cmd := NewNamespaceCommand()
	cmd.SetArgs([]string{"remove-member", "team-alpha", "ghost"})
	err := cmd.Execute()
	assert.Error(t, err)
}

func TestNsDelete_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodDelete, r.Method)
		assert.Equal(t, "/api/v1/namespaces/old-team", r.URL.Path)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	nsCfgFile(t, server.URL)

	cmd := NewNamespaceCommand()
	cmd.SetArgs([]string{"delete", "old-team"})
	require.NoError(t, cmd.Execute())
}

func TestNsDelete_Forbidden(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		w.Write([]byte(`{"error":"only owner can delete"}`))
	}))
	defer server.Close()
	nsCfgFile(t, server.URL)

	cmd := NewNamespaceCommand()
	cmd.SetArgs([]string{"delete", "other-team"})
	err := cmd.Execute()
	assert.Error(t, err)
}

func TestNsUse_Success(t *testing.T) {
	// ns use writes to config — use a real config file
	cfgFile, err := os.CreateTemp("", "ns-use-config-*.json")
	require.NoError(t, err)
	defer os.Remove(cfgFile.Name())
	cfgFile.WriteString(`{"current_context":"default","contexts":{"default":{"server":"http://test","access_token":"tok"}}}`)
	cfgFile.Close()
	t.Setenv("ONESYSTEM_CONFIG", cfgFile.Name())

	cmd := NewNamespaceCommand()
	cmd.SetArgs([]string{"use", "team-alpha"})
	require.NoError(t, cmd.Execute())

	// Verify the namespace was written to config
	data, _ := os.ReadFile(cfgFile.Name())
	assert.Contains(t, string(data), "team-alpha")
}
