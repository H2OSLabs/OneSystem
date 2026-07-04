package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClient_Logout_Success(t *testing.T) {
	cache := &tokenCache{
		tokens: make(map[string]*CachedToken),
	}
	// Pre-populate cache
	cache.set("access_token_123", &UserInfo{Sub: "user-123"}, 5*time.Minute)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/oauth/logout", r.URL.Path)
		assert.Equal(t, "POST", r.Method)

		var req LogoutRequest
		err := json.NewDecoder(r.Body).Decode(&req)
		require.NoError(t, err)
		assert.Equal(t, "access_token_123", req.AccessToken)
		assert.Equal(t, "refresh_token_456", req.RefreshToken)
		assert.Equal(t, "session_token_789", req.SessionToken)
		assert.Equal(t, "onesystem-cli", req.ClientId)

		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"success": true}`))
	}))
	defer server.Close()

	client := NewClient(server.URL)
	// Inject cache to verify removal
	client.cache = cache

	err := client.Logout("access_token_123", "refresh_token_456", "session_token_789", "onesystem-cli")
	require.NoError(t, err)

	// Verify token is removed from cache
	assert.Nil(t, cache.get("access_token_123"))
}

func TestClient_Logout_Failure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error": "logout failed"}`))
	}))
	defer server.Close()

	client := NewClient(server.URL)
	err := client.Logout("access_token_123", "", "", "onesystem-cli")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "logout failed with status 500")
}
