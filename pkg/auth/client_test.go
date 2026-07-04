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

func TestNewClient(t *testing.T) {
	client := NewClient("http://localhost:8080")
	assert.NotNil(t, client)
	assert.Equal(t, "http://localhost:8080", client.baseURL)
	assert.NotNil(t, client.httpClient)
	assert.NotNil(t, client.cache)
	assert.NotNil(t, client.cache.tokens)
}

func TestClient_NativeLogin_Success(t *testing.T) {
	// Create mock OneAuth server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Mock OIDC Discovery
		if r.URL.Path == "/.well-known/openid-configuration" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(OIDCConfiguration{
				Issuer: "http://localhost:8080",
			})
			return
		}

		// Verify request
		assert.Equal(t, "/oauth/native/cli", r.URL.Path)
		assert.Equal(t, "POST", r.Method)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))

		// Decode request
		var req NativeLoginRequest
		err := json.NewDecoder(r.Body).Decode(&req)
		require.NoError(t, err)
		assert.Equal(t, "onesystem-cli", req.ClientId)
		assert.Equal(t, "admin", req.Username)
		assert.Equal(t, "password", req.Password)
		assert.NotEmpty(t, req.CodeVerifier)

		// Return success response
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(TokenResponse{
			AccessToken:  "access_token_123",
			RefreshToken: "refresh_token_456",
			ExpiresIn:    3600,
			UserInfo: &UserInfo{
				Sub:      "user-123",
				Email:    "admin@example.com",
				Username: "admin",
				Active:   true,
			},
		})
	}))
	defer server.Close()

	// Test login
	client := NewClient(server.URL)
	resp, err := client.NativeLogin("admin", "password")

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "access_token_123", resp.AccessToken)
	assert.Equal(t, "refresh_token_456", resp.RefreshToken)
	assert.Equal(t, 3600, resp.ExpiresIn)
	require.NotNil(t, resp.UserInfo)
	assert.Equal(t, "admin", resp.UserInfo.Username)
	assert.Equal(t, "admin@example.com", resp.UserInfo.Email)
}

func TestClient_NativeLogin_InvalidCredentials(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/.well-known/openid-configuration" {
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(OIDCConfiguration{})
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"error": "invalid credentials"}`))
	}))
	defer server.Close()

	client := NewClient(server.URL)
	resp, err := client.NativeLogin("admin", "wrong-password")

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "login failed with status 401")
}

func TestClient_VerifyToken_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/oauth/token/verify", r.URL.Path)
		assert.Equal(t, "POST", r.Method)

		var req VerifyTokenRequest
		err := json.NewDecoder(r.Body).Decode(&req)
		require.NoError(t, err)
		assert.Equal(t, "valid_token", req.Token)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(VerifyTokenResponse{
			Active:   true,
			Sub:      "user-123",
			Username: "testuser",
		})
	}))
	defer server.Close()

	client := NewClient(server.URL)
	userInfo, err := client.VerifyToken("valid_token")

	require.NoError(t, err)
	assert.NotNil(t, userInfo)
	assert.Equal(t, "user-123", userInfo.Sub)
	assert.Equal(t, "testuser", userInfo.Username)
	assert.True(t, userInfo.Active)
}

func TestClient_VerifyToken_InvalidToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(VerifyTokenResponse{
			Active: false,
		})
	}))
	defer server.Close()

	client := NewClient(server.URL)
	userInfo, err := client.VerifyToken("invalid_token")

	assert.Error(t, err)
	assert.Nil(t, userInfo)
	assert.Contains(t, err.Error(), "token is not active")
}

func TestClient_VerifyToken_ServerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error": "internal server error"}`))
	}))
	defer server.Close()

	client := NewClient(server.URL)
	userInfo, err := client.VerifyToken("some_token")

	assert.Error(t, err)
	assert.Nil(t, userInfo)
	assert.Contains(t, err.Error(), "token verification failed with status 500")
}

func TestClient_VerifyToken_Cache(t *testing.T) {
	callCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(VerifyTokenResponse{
			Active:   true,
			Sub:      "user-123",
			Username: "testuser",
		})
	}))
	defer server.Close()

	client := NewClient(server.URL)

	// First call should hit the server
	userInfo1, err := client.VerifyToken("cached_token")
	require.NoError(t, err)
	assert.NotNil(t, userInfo1)
	assert.Equal(t, 1, callCount)

	// Second call with same token should use cache
	userInfo2, err := client.VerifyToken("cached_token")
	require.NoError(t, err)
	assert.NotNil(t, userInfo2)
	assert.Equal(t, 1, callCount) // No additional call

	// Verify both results are the same
	assert.Equal(t, userInfo1.Sub, userInfo2.Sub)
}

func TestClient_RefreshToken_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/oauth/refresh", r.URL.Path)
		assert.Equal(t, "POST", r.Method)

		var req map[string]string
		err := json.NewDecoder(r.Body).Decode(&req)
		require.NoError(t, err)
		assert.Equal(t, "refresh_token_456", req["refresh_token"])
		assert.Equal(t, "onesystem-cli", req["client_id"])

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(TokenResponse{
			AccessToken:  "new_access_token",
			RefreshToken: "new_refresh_token",
			ExpiresIn:    3600,
		})
	}))
	defer server.Close()

	client := NewClient(server.URL)
	resp, err := client.RefreshToken("refresh_token_456", "onesystem-cli")

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "new_access_token", resp.AccessToken)
	assert.Equal(t, "new_refresh_token", resp.RefreshToken)
	assert.Equal(t, 3600, resp.ExpiresIn)
}

func TestClient_RefreshToken_InvalidRefreshToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"error": "invalid refresh token"}`))
	}))
	defer server.Close()

	client := NewClient(server.URL)
	resp, err := client.RefreshToken("invalid_refresh_token", "onesystem-cli")

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "token refresh failed with status 401")
}

func TestTokenCache_GetSet(t *testing.T) {
	cache := &tokenCache{
		tokens: make(map[string]*CachedToken),
	}

	userInfo := &UserInfo{
		Sub:      "user-123",
		Username: "testuser",
		Email:    "user@example.com",
	}

	// Initially empty
	assert.Nil(t, cache.get("token1"))

	// Set and get
	cache.set("token1", userInfo, 5*time.Minute)
	cached := cache.get("token1")
	require.NotNil(t, cached)
	assert.Equal(t, userInfo.Sub, cached.UserInfo.Sub)
}

func TestTokenCache_Expiration(t *testing.T) {
	cache := &tokenCache{
		tokens: make(map[string]*CachedToken),
	}

	userInfo := &UserInfo{
		Sub:      "user-123",
		Username: "testuser",
	}

	// Set with very short TTL
	cache.set("token1", userInfo, 1*time.Millisecond)

	// Wait for expiration
	time.Sleep(5 * time.Millisecond)

	// Should return nil for expired token
	cached := cache.get("token1")
	assert.Nil(t, cached)
}

func TestTokenCache_Cleanup(t *testing.T) {
	cache := &tokenCache{
		tokens: make(map[string]*CachedToken),
	}

	userInfo := &UserInfo{Sub: "user-123"}

	// Add multiple tokens with different expiration times
	cache.set("token1", userInfo, 1*time.Millisecond) // Will expire soon
	cache.set("token2", userInfo, 10*time.Minute)     // Will not expire

	// Wait for token1 to expire
	time.Sleep(5 * time.Millisecond)

	// Initial state: 2 tokens in cache
	cache.mu.RLock()
	assert.Len(t, cache.tokens, 2)
	cache.mu.RUnlock()

	// Run cleanup
	cache.Cleanup()

	// After cleanup: only token2 should remain
	cache.mu.RLock()
	assert.Len(t, cache.tokens, 1)
	assert.NotNil(t, cache.tokens["token2"])
	_, hasToken1 := cache.tokens["token1"]
	assert.False(t, hasToken1)
	cache.mu.RUnlock()
}

func TestTokenCache_ConcurrentAccess(t *testing.T) {
	cache := &tokenCache{
		tokens: make(map[string]*CachedToken),
	}

	userInfo := &UserInfo{Sub: "user-123"}

	// Test concurrent reads and writes
	done := make(chan bool)
	for i := 0; i < 10; i++ {
		go func(id int) {
			token := "token"
			cache.set(token, userInfo, 5*time.Minute)
			_ = cache.get(token)
			done <- true
		}(i)
	}

	// Wait for all goroutines
	for i := 0; i < 10; i++ {
		<-done
	}

	// Verify cache is still functional
	cached := cache.get("token")
	require.NotNil(t, cached)
	assert.Equal(t, "user-123", cached.UserInfo.Sub)
}

func TestClient_VerifyToken_NoUserInfo(t *testing.T) {
	// This test scenario might be different now because VerifyToken Response is flat.
	// We'll test "Active: true" check mainly.
	// If VerifyTokenResponse is flat, checking for nil UserInfo via "nested struct" logic is slightly different
	// but in client.go we construct UserInfo manually from the flat response.
	// The function checks `verifyResp.Active`.
	// If `Active` is true but other fields are empty, it might still return a UserInfo struct with empty fields.
	// So "NoUserInfo" test might need adjustment or deletion if it's no longer a distinct failure case other than "Not Active".
	// Let's assume we want to test if `Active` is false.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(VerifyTokenResponse{
			Active: false,
		})
	}))
	defer server.Close()

	client := NewClient(server.URL)
	userInfo, err := client.VerifyToken("some_token")

	assert.Error(t, err)
	assert.Nil(t, userInfo)
	assert.Contains(t, err.Error(), "token is not active")
}

func TestClient_GetOIDCConfiguration(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/.well-known/openid-configuration" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(OIDCConfiguration{
				Issuer:                "http://localhost:8080",
				AuthorizationEndpoint: "http://localhost:8080/auth",
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	client := NewClient(server.URL)
	config, err := client.GetOIDCConfiguration()

	require.NoError(t, err)
	assert.NotNil(t, config)
	assert.Equal(t, "http://localhost:8080", config.Issuer)

	// Test caching
	// Kill server to prove we don't hit it again
	server.Close()
	config2, err := client.GetOIDCConfiguration()
	require.NoError(t, err)
	assert.Equal(t, config, config2)
}
