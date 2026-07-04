package auth

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// Client is a OneAuth client
type Client struct {
	baseURL    string
	httpClient *http.Client
	cache      *tokenCache
	oidcConfig *OIDCConfiguration
}

// tokenCache caches verified tokens
type tokenCache struct {
	mu     sync.RWMutex
	tokens map[string]*CachedToken
}

// CachedToken represents a cached token with expiration
type CachedToken struct {
	UserInfo  *UserInfo
	ExpiresAt time.Time
}

// NewClient creates a new OneAuth client
func NewClient(baseURL string) *Client {
	return &Client{
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
		cache: &tokenCache{
			tokens: make(map[string]*CachedToken),
		},
	}
}

// OIDCConfiguration represents the OpenID Connect discovery response
type OIDCConfiguration struct {
	Issuer                string   `json:"issuer"`
	AuthorizationEndpoint string   `json:"authorization_endpoint"`
	TokenEndpoint         string   `json:"token_endpoint"`
	UserinfoEndpoint      string   `json:"userinfo_endpoint"`
	RevocationEndpoint    string   `json:"revocation_endpoint"`
	JwksUri               string   `json:"jwks_uri"`
	ScopesSupported       []string `json:"scopes_supported"`
}

// GetOIDCConfiguration fetches the OpenID Connect configuration
func (c *Client) GetOIDCConfiguration() (*OIDCConfiguration, error) {
	if c.oidcConfig != nil {
		return c.oidcConfig, nil
	}

	resp, err := c.httpClient.Get(c.baseURL + "/.well-known/openid-configuration")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch OIDC configuration: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("OIDC discovery failed with status %d", resp.StatusCode)
	}

	var config OIDCConfiguration
	if err := json.NewDecoder(resp.Body).Decode(&config); err != nil {
		return nil, fmt.Errorf("failed to decode OIDC configuration: %w", err)
	}

	c.oidcConfig = &config
	return &config, nil
}

// NativeLoginRequest represents a native login request for CLI
type NativeLoginRequest struct {
	ClientId     string `json:"client_id"`
	Username     string `json:"username"`
	Password     string `json:"password"`
	CodeVerifier string `json:"code_verifier"`
	Scope        string `json:"scope"`
}

// TokenResponse represents a token response from OneAuth
type TokenResponse struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	ExpiresIn    int       `json:"expires_in"`
	TokenType    string    `json:"token_type"`
	IdToken      string    `json:"id_token"`
	Scope        string    `json:"scope"`
	SessionToken string    `json:"session_token,omitempty"`
	UserInfo     *UserInfo `json:"user_info,omitempty"`
}

// UserInfo represents user information from token or /userinfo endpoint
type UserInfo struct {
	Sub         string `json:"sub"`
	Email       string `json:"email"`
	Username    string `json:"username"`
	Phone       string `json:"phone"`
	PhoneNumber string `json:"phone_number"` // OIDC standard field
	Name        string `json:"name"`
	Active      bool   `json:"active"`
}

// GetPhone returns the phone number from either field.
func (u *UserInfo) GetPhone() string {
	if u.Phone != "" {
		return u.Phone
	}
	return u.PhoneNumber
}

// VerifyTokenRequest represents a token verification request
type VerifyTokenRequest struct {
	Token string `json:"token"`
}

// VerifyTokenResponse represents a token verification response
// Hydra introspection returns standard fields + "ext" with custom claims
// set during consent (e.g. phone_number, email, name).
type VerifyTokenResponse struct {
	Active   bool                   `json:"active"`
	Sub      string                 `json:"sub"`
	Username string                 `json:"username"`
	Exp      int64                  `json:"exp"`
	Iat      int64                  `json:"iat"`
	Ext      map[string]interface{} `json:"ext"` // custom claims from consent session
}

// NativeLogin performs native login using the simplified endpoint
func (c *Client) NativeLogin(username, password string) (*TokenResponse, error) {
	// Generate PKCE pair
	verifier, _, err := GeneratePKCEPair()
	if err != nil {
		return nil, fmt.Errorf("failed to generate PKCE pair: %w", err)
	}

	req := NativeLoginRequest{
		ClientId:     "onesystem-cli",
		Username:     username,
		Password:     password,
		CodeVerifier: verifier,
		Scope:        "openid profile offline",
	}

	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal login request: %w", err)
	}

	resp, err := c.httpClient.Post(
		c.baseURL+"/oauth/native/cli",
		"application/json",
		bytes.NewBuffer(body),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to send login request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("login failed with status %d: %s", resp.StatusCode, string(bodyBytes))
	}

	var tokenResp TokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&tokenResp); err != nil {
		return nil, fmt.Errorf("failed to decode token response: %w", err)
	}

	return &tokenResp, nil
}

// VerifyToken verifies an access token
func (c *Client) VerifyToken(token string) (*UserInfo, error) {
	// Check cache first
	if cached := c.cache.get(token); cached != nil {
		return cached.UserInfo, nil
	}

	req := VerifyTokenRequest{
		Token: token,
	}

	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal verify request: %w", err)
	}

	resp, err := c.httpClient.Post(
		c.baseURL+"/oauth/token/verify",
		"application/json",
		bytes.NewBuffer(body),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to send verify request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("token verification failed with status %d: %s", resp.StatusCode, string(bodyBytes))
	}

	var verifyResp VerifyTokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&verifyResp); err != nil {
		return nil, fmt.Errorf("failed to decode verify response: %w", err)
	}

	if !verifyResp.Active {
		return nil, fmt.Errorf("token is not active")
	}

	userInfo := &UserInfo{
		Sub:      verifyResp.Sub,
		Username: verifyResp.Username,
		Active:   verifyResp.Active,
	}

	// Extract custom claims from Hydra's "ext" field (set during consent).
	// These include phone_number, email, name, etc.
	if ext := verifyResp.Ext; ext != nil {
		if phone, ok := ext["phone_number"].(string); ok {
			userInfo.PhoneNumber = phone
		}
		if email, ok := ext["email"].(string); ok && userInfo.Email == "" {
			userInfo.Email = email
		}
		if name, ok := ext["name"].(string); ok && userInfo.Name == "" {
			userInfo.Name = name
		}
		// Also check nested traits (legacy format)
		if traits, ok := ext["traits"].(map[string]interface{}); ok {
			if phone, ok := traits["phone"].(string); ok && userInfo.GetPhone() == "" {
				userInfo.Phone = phone
			}
			if email, ok := traits["email"].(string); ok && userInfo.Email == "" {
				userInfo.Email = email
			}
		}
	}

	// Fallback: If Username is empty (e.g. OIDC provider didn't return it in introspection),
	// use Sub (Subject ID) as the username to ensure we have a valid identity.
	if userInfo.Username == "" {
		userInfo.Username = verifyResp.Sub
	}

	// Cache the result for 5 minutes
	c.cache.set(token, userInfo, 5*time.Minute)

	return userInfo, nil
}

// GetUserInfo fetches complete user profile from the /userinfo endpoint
func (c *Client) GetUserInfo(accessToken string) (*UserInfo, error) {
	req, err := http.NewRequest("GET", c.baseURL+"/userinfo", nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send userinfo request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("userinfo request failed with status %d: %s", resp.StatusCode, string(bodyBytes))
	}

	var userInfo UserInfo
	if err := json.NewDecoder(resp.Body).Decode(&userInfo); err != nil {
		return nil, fmt.Errorf("failed to decode userinfo response: %w", err)
	}

	return &userInfo, nil
}

// RefreshToken refreshes an access token
func (c *Client) RefreshToken(refreshToken, clientID string) (*TokenResponse, error) {
	if clientID == "" {
		clientID = "onesystem-cli" // fallback default
	}
	req := map[string]string{
		"refresh_token": refreshToken,
		"client_id":     clientID,
	}

	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal refresh request: %w", err)
	}

	resp, err := c.httpClient.Post(
		c.baseURL+"/api/oauth/refresh",
		"application/json",
		bytes.NewBuffer(body),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to send refresh request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("token refresh failed with status %d: %s", resp.StatusCode, string(bodyBytes))
	}

	var tokenResp TokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&tokenResp); err != nil {
		return nil, fmt.Errorf("failed to decode token response: %w", err)
	}

	return &tokenResp, nil
}

// LogoutRequest represents a logout request
type LogoutRequest struct {
	AccessToken  string `json:"access_token,omitempty"`
	RefreshToken string `json:"refresh_token,omitempty"`
	SessionToken string `json:"session_token,omitempty"`
	ClientId     string `json:"client_id,omitempty"`
}

// Logout performs a logout by revoking tokens and session
func (c *Client) Logout(accessToken, refreshToken, sessionToken, clientId string) error {
	req := LogoutRequest{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		SessionToken: sessionToken,
		ClientId:     clientId,
	}

	body, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("failed to marshal logout request: %w", err)
	}

	resp, err := c.httpClient.Post(
		c.baseURL+"/api/oauth/logout",
		"application/json",
		bytes.NewBuffer(body),
	)
	if err != nil {
		return fmt.Errorf("failed to send logout request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		// Even if logout fails upstream, we should probably clear local cache?
		// For now, let's report error but still clear cache if possible?
		// No, let's strictly follow upstream response.
		return fmt.Errorf("logout failed with status %d: %s", resp.StatusCode, string(bodyBytes))
	}

	// Remove from cache if access token is provided
	if accessToken != "" {
		c.cache.remove(accessToken)
	}

	return nil
}

// tokenCache methods

func (tc *tokenCache) get(token string) *CachedToken {
	tc.mu.Lock()
	defer tc.mu.Unlock()

	cached, ok := tc.tokens[token]
	if !ok {
		return nil
	}

	// Check if expired
	if time.Now().After(cached.ExpiresAt) {
		delete(tc.tokens, token)
		return nil
	}

	return cached
}

func (tc *tokenCache) set(token string, userInfo *UserInfo, ttl time.Duration) {
	tc.mu.Lock()
	defer tc.mu.Unlock()

	tc.tokens[token] = &CachedToken{
		UserInfo:  userInfo,
		ExpiresAt: time.Now().Add(ttl),
	}
}

// Cleanup removes expired tokens from cache
func (tc *tokenCache) Cleanup() {
	tc.mu.Lock()
	defer tc.mu.Unlock()

	now := time.Now()
	for token, cached := range tc.tokens {
		if now.After(cached.ExpiresAt) {
			delete(tc.tokens, token)
		}
	}
}

// remove removes a specific token from cache
func (tc *tokenCache) remove(token string) {
	tc.mu.Lock()
	defer tc.mu.Unlock()
	delete(tc.tokens, token)
}
