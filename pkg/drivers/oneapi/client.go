package oneapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"io"
	"net/http"
	"strings"
	"time"
)

// Client is the HTTP client for OneAPI.
type Client struct {
	baseURL    string
	adminToken string
	httpClient *http.Client
}

// NewClient creates a new OneAPI client.
func NewClient(baseURL, adminToken string) *Client {
	return &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		adminToken: adminToken,
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

// --- low-level HTTP ---

func (c *Client) doRequest(ctx context.Context, method, path string, body interface{}, result interface{}) error {
	return c.doRequestWithAuth(ctx, method, path, body, result, c.adminToken)
}

func (c *Client) doRequestWithAuth(ctx context.Context, method, path string, body interface{}, result interface{}, bearer string) error {
	var bodyReader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("marshal request body: %w", err)
		}
		bodyReader = bytes.NewReader(b)
	}

	url := c.baseURL + path
	req, err := http.NewRequestWithContext(ctx, method, url, bodyReader)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("http %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("http %s %s returned %d: %s", method, path, resp.StatusCode, string(respBody))
	}

	if result == nil {
		return nil
	}

	// Try to parse as OneAPI Envelope {success, message, data?}.
	var env Envelope
	if jsonErr := json.Unmarshal(respBody, &env); jsonErr == nil && (env.Success || env.Message != "" || env.Data != nil) {
		if !env.Success {
			return fmt.Errorf("OneAPI error: %s", env.Message)
		}
		if env.Data != nil && result != nil {
			return json.Unmarshal(env.Data, result)
		}
		return nil
	}

	// Fallback: direct unmarshal (non-envelope responses)
	return json.Unmarshal(respBody, result)
}

// --- Channel API ---

// GetChannelByID fetches a channel by ID.
func (c *Client) GetChannelByID(ctx context.Context, id int) (*Channel, error) {
	var ch Channel
	err := c.doRequest(ctx, "GET", fmt.Sprintf("/api/channel/%d", id), nil, &ch)
	return &ch, err
}

// CreateChannel creates a new channel.
// SynWrapper's POST /api/channel/ returns only {success:true}; we follow up with FindChannelByName to get the ID.
func (c *Client) CreateChannel(ctx context.Context, req CreateChannelReq) (*Channel, error) {
	if err := c.doRequest(ctx, "POST", "/api/channel/", req, nil); err != nil {
		return nil, err
	}
	return c.FindChannelByName(ctx, req.Name)
}

// UpdateChannel updates an existing channel.
func (c *Client) UpdateChannel(ctx context.Context, patch ChannelPatch) error {
	return c.doRequest(ctx, "PUT", "/api/channel/", patch, nil)
}

// DeleteChannel deletes a channel by ID.
func (c *Client) DeleteChannel(ctx context.Context, id int) error {
	return c.doRequest(ctx, "DELETE", fmt.Sprintf("/api/channel/%d", id), nil, nil)
}

// ListChannels returns all channels via paginated API calls.
func (c *Client) ListChannels(ctx context.Context) ([]Channel, error) {
	var all []Channel
	page := 0
	pageSize := 100
	for {
		var channels []Channel
		path := fmt.Sprintf("/api/channel/?p=%d&page_size=%d", page, pageSize)
		if err := c.doRequest(ctx, "GET", path, nil, &channels); err != nil {
			return nil, err
		}
		all = append(all, channels...)
		if len(channels) < pageSize {
			break
		}
		page++
	}
	return all, nil
}

// FindChannelByName searches all channels for one with the given name.
func (c *Client) FindChannelByName(ctx context.Context, name string) (*Channel, error) {
	page := 0
	pageSize := 100
	for {
		var channels []Channel
		path := fmt.Sprintf("/api/channel/?p=%d&page_size=%d", page, pageSize)
		if err := c.doRequest(ctx, "GET", path, nil, &channels); err != nil {
			return nil, err
		}
		for i := range channels {
			if channels[i].Name == name {
				return &channels[i], nil
			}
		}
		if len(channels) < pageSize {
			break
		}
		page++
	}
	return nil, fmt.Errorf("channel %q not found", name)
}

// AddChannelBalance increases a channel's balance.
func (c *Client) AddChannelBalance(ctx context.Context, id int, deltaUSD float64) error {
	ch, err := c.GetChannelByID(ctx, id)
	if err != nil {
		return err
	}
	patch := ChannelPatch{
		ID:      id,
		Balance: ch.Balance + deltaUSD,
	}
	return c.UpdateChannel(ctx, patch)
}

// --- User API ---

// GetUsers fetches paginated users.
func (c *Client) GetUsers(ctx context.Context, page, pageSize int) ([]User, error) {
	var users []User
	path := fmt.Sprintf("/api/user/?p=%d&page_size=%d", page, pageSize)
	err := c.doRequest(ctx, "GET", path, nil, &users)
	return users, err
}

// GetUserByID fetches a user by ID.
func (c *Client) GetUserByID(ctx context.Context, id int) (*User, error) {
	var user User
	err := c.doRequest(ctx, "GET", fmt.Sprintf("/api/user/%d", id), nil, &user)
	return &user, err
}

// CreateUser creates a new user.
func (c *Client) CreateUser(ctx context.Context, req CreateUserReq) (*User, error) {
	var user User
	err := c.doRequest(ctx, "POST", "/api/user/", req, &user)
	return &user, err
}

// UpdateUserGroup sets the user's group field.
func (c *Client) UpdateUserGroup(ctx context.Context, userID int, group string) error {
	body := map[string]interface{}{
		"id":    userID,
		"group": group,
	}
	return c.doRequest(ctx, "PUT", "/api/user/", body, nil)
}

// EnsureUser creates a user if it doesn't exist, returns existing user if it does.
func (c *Client) EnsureUser(ctx context.Context, username, defaultPassword string) (*User, error) {
	safeUsername := sanitizeUsername(username)
	// Search by sanitized username across pages
	page := 0
	for {
		users, err := c.GetUsers(ctx, page, 100)
		if err != nil {
			return nil, err
		}
		for i := range users {
			if users[i].Username == safeUsername {
				return &users[i], nil
			}
		}
		if len(users) < 100 {
			break
		}
		page++
	}

	// Not found, create (username must be ≤12 chars per OneAPI schema).
	// POST /api/user/ returns only {success:true} — re-fetch the user from the list to get ID and token.
	if _, err := c.CreateUser(ctx, CreateUserReq{
		Username:    safeUsername,
		Password:    defaultPassword,
		DisplayName: sanitizeDisplayName(username),
		Email:       safeUsername + "@oneapi.local",
		Group:       "default",
	}); err != nil {
		return nil, err
	}
	// Re-search for the created user to get their ID and auto-generated access_token.
	page = 0
	for {
		users, err := c.GetUsers(ctx, page, 100)
		if err != nil {
			return nil, fmt.Errorf("re-fetch user after create: %w", err)
		}
		for i := range users {
			if users[i].Username == safeUsername {
				return &users[i], nil
			}
		}
		if len(users) < 100 {
			break
		}
		page++
	}
	return nil, fmt.Errorf("user %q created but not found in list", safeUsername)
}

// GetUserAccessToken returns the user's API access token.
// Admin list API returns access_token in the paginated user list.
// For new users with no token yet, falls back to login-based token generation.
func (c *Client) GetUserAccessToken(ctx context.Context, userID int) (string, error) {
	page := 0
	for {
		users, err := c.GetUsers(ctx, page, 100)
		if err != nil {
			return "", err
		}
		for _, u := range users {
			if u.ID == userID && u.AccessToken != "" {
				return u.AccessToken, nil
			}
		}
		if len(users) < 100 {
			break
		}
		page++
	}
	return "", fmt.Errorf("access token not found for user %d (no token generated yet)", userID)
}

// generateUserTokenByLogin logs in as the user and calls GET /api/user/token to create their access token.
// Only needed for newly created users before they have an access_token.
func (c *Client) generateUserTokenByLogin(ctx context.Context, username, password string) (string, error) {
	loginBody, _ := json.Marshal(map[string]string{"username": username, "password": password})
	loginReq, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/api/user/login", bytes.NewReader(loginBody))
	if err != nil {
		return "", err
	}
	loginReq.Header.Set("Content-Type", "application/json")

	loginResp, err := c.httpClient.Do(loginReq)
	if err != nil {
		return "", fmt.Errorf("login request failed: %w", err)
	}
	defer loginResp.Body.Close()

	var sessionCookie string
	for _, cookie := range loginResp.Cookies() {
		if cookie.Name == "session" {
			sessionCookie = cookie.Value
		}
	}
	if sessionCookie == "" {
		return "", fmt.Errorf("no session cookie returned for user %q", username)
	}

	tokenReq, err := http.NewRequestWithContext(ctx, "GET", c.baseURL+"/api/user/token", nil)
	if err != nil {
		return "", err
	}
	tokenReq.Header.Set("Cookie", "session="+sessionCookie)

	tokenResp, err := c.httpClient.Do(tokenReq)
	if err != nil {
		return "", fmt.Errorf("token generation request failed: %w", err)
	}
	defer tokenResp.Body.Close()

	tokenBody, _ := io.ReadAll(tokenResp.Body)
	var env Envelope
	if err := json.Unmarshal(tokenBody, &env); err != nil || !env.Success {
		return "", fmt.Errorf("token generation failed: %s", env.Message)
	}
	var token string
	if err := json.Unmarshal(env.Data, &token); err != nil {
		return "", fmt.Errorf("parse token response: %w", err)
	}
	return token, nil
}

// sanitizeUsername truncates a userRef to ≤12 chars for OneAPI's username field.
// For strings longer than 12 chars, uses a deterministic 10-char "os"+CRC32hex hash.
func sanitizeUsername(userRef string) string {
	if len(userRef) <= 12 {
		return userRef
	}
	return fmt.Sprintf("os%08x", crc32.ChecksumIEEE([]byte(userRef)))
}

// sanitizeDisplayName truncates a display name to ≤20 chars (OneAPI schema limit).
func sanitizeDisplayName(s string) string {
	if len(s) <= 20 {
		return s
	}
	return s[:20]
}

// --- Token API ---

// CreateToken creates a new token for a user.
func (c *Client) CreateToken(ctx context.Context, userBearer string, req CreateTokenReq) (*Token, error) {
	var token Token
	err := c.doRequestWithAuth(ctx, "POST", "/api/token/", req, &token, userBearer)
	return &token, err
}

// GetTokenByID fetches a token by ID.
func (c *Client) GetTokenByID(ctx context.Context, userBearer string, id int) (*Token, error) {
	var token Token
	err := c.doRequestWithAuth(ctx, "GET", fmt.Sprintf("/api/token/%d", id), nil, &token, userBearer)
	return &token, err
}

// ListTokens lists all tokens for a user.
func (c *Client) ListTokens(ctx context.Context, userBearer string) ([]Token, error) {
	var tokens []Token
	err := c.doRequestWithAuth(ctx, "GET", "/api/token/", nil, &tokens, userBearer)
	return tokens, err
}

// UpdateToken updates a token.
func (c *Client) UpdateToken(ctx context.Context, userBearer string, patch TokenPatch) error {
	return c.doRequestWithAuth(ctx, "PUT", "/api/token/", patch, nil, userBearer)
}

// DeleteToken deletes a token.
func (c *Client) DeleteToken(ctx context.Context, userBearer string, id int) error {
	return c.doRequestWithAuth(ctx, "DELETE", fmt.Sprintf("/api/token/%d", id), nil, nil, userBearer)
}
