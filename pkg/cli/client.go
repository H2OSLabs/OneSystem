package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/h2os/onesystem/pkg/models"
)

// Client is a OneSystem API client
type Client struct {
	baseURL     string
	accessToken string
	httpClient  *http.Client
}

// NewClient creates a new API client
func NewClient(baseURL, accessToken string) *Client {
	return &Client{
		baseURL:     baseURL,
		accessToken: accessToken,
		httpClient:  &http.Client{},
	}
}

// doRequest performs an HTTP request
func (c *Client) doRequest(method, path string, body interface{}) (*http.Response, error) {
	var bodyReader io.Reader
	if body != nil {
		jsonBody, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal request body: %w", err)
		}
		bodyReader = bytes.NewBuffer(jsonBody)
	}

	req, err := http.NewRequest(method, c.baseURL+path, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	if c.accessToken != "" {
		req.Header.Set("Authorization", "Bearer "+c.accessToken)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}

	return resp, nil
}

// CreateResource creates a new resource
func (c *Client) CreateResource(resource string, body map[string]interface{}, namespace string) (map[string]interface{}, error) {
	path := "/api/v1/" + resource
	if namespace != "" {
		path += "?namespace=" + namespace
	}
	resp, err := c.doRequest("POST", path, body)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("failed to create resource (status %d): %s", resp.StatusCode, string(body))
	}

	var result map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return result, nil
}

// GetResource retrieves a resource by resource type and name.
// If namespace is non-empty, the request is scoped to that namespace.
func (c *Client) GetResource(resource, name, namespace string) (map[string]interface{}, error) {
	path := fmt.Sprintf("/api/v1/%s/%s", resource, name)
	if namespace != "" {
		path += "?namespace=" + namespace
	}
	resp, err := c.doRequest("GET", path, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("failed to get resource (status %d): %s", resp.StatusCode, string(body))
	}

	var result map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return result, nil
}

// ListResources lists resources of a given resource type.
// If namespace is non-empty, the request is scoped to that namespace.
func (c *Client) ListResources(resource string, page, size int, namespace string) (map[string]interface{}, error) {
	path := fmt.Sprintf("/api/v1/%s?page=%d&size=%d", resource, page, size)
	if namespace == "*" {
		path += "&all_namespaces=true"
	} else if namespace != "" {
		path += "&namespace=" + namespace
	}
	resp, err := c.doRequest("GET", path, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("failed to list resources (status %d): %s", resp.StatusCode, string(body))
	}

	var result map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return result, nil
}

// UpdateResource updates a resource
func (c *Client) UpdateResource(resource, name string, body map[string]interface{}, namespace string) (map[string]interface{}, error) {
	path := fmt.Sprintf("/api/v1/%s/%s", resource, name)
	if namespace != "" {
		path += "?namespace=" + namespace
	}
	resp, err := c.doRequest("PUT", path, body)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("failed to update resource (status %d): %s", resp.StatusCode, string(body))
	}

	var result map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return result, nil
}

// DeleteResource deletes a resource.
// If namespace is non-empty, the request is scoped to that namespace.
func (c *Client) DeleteResource(resource, name, namespace string) error {
	path := fmt.Sprintf("/api/v1/%s/%s", resource, name)
	if namespace != "" {
		path += "?namespace=" + namespace
	}
	resp, err := c.doRequest("DELETE", path, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("failed to delete resource (status %d): %s", resp.StatusCode, string(body))
	}

	return nil
}

// SearchResources searches resources using OneQL
func (c *Client) SearchResources(resource, query string, page, size int, namespace string) (map[string]interface{}, error) {
	// SearchResources needs the Kind (PascalCase) in the request body.
	// The resource name is passed here, but we look up the Kind for the request.
	kind := resource // fallback: pass as-is
	if resolved, ok := models.ResourceToKind(resource); ok {
		kind = resolved
	}
	req := map[string]interface{}{
		"kind": kind,
		"q":    query,
		"page": page,
		"size": size,
	}
	if namespace == "*" {
		req["all_namespaces"] = true
	} else if namespace != "" {
		req["namespace"] = namespace
	}

	resp, err := c.doRequest("POST", "/api/v1/resources/search", req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("failed to search resources (status %d): %s", resp.StatusCode, string(body))
	}

	var result map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return result, nil
}

// SSHCertResponse represents the response from the SSH certificate endpoint.
type SSHCertResponse struct {
	Username   string `json:"username"`
	PrivateKey string `json:"private_key"` // Base64-encoded SSH private key
	Cert       string `json:"cert"`        // Base64-encoded SSH certificate
	ExpiresAt  string `json:"expires_at"`
	ProxyAddr  string `json:"proxy_addr"` // Teleport proxy address
}

// RequestSSHCert requests an SSH certificate from the Teleport Certificate Bridge.
func (c *Client) RequestSSHCert(node string, logins []string, ttl string) (*SSHCertResponse, error) {
	req := map[string]interface{}{
		"node": node,
	}
	if len(logins) > 0 {
		req["logins"] = logins
	}
	if ttl != "" {
		req["ttl"] = ttl
	}

	resp, err := c.doRequest("POST", "/api/v1/ssh/cert", req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("failed to get SSH certificate (status %d): %s", resp.StatusCode, string(body))
	}

	var result SSHCertResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode SSH cert response: %w", err)
	}

	return &result, nil
}

// SSHCACertRequest represents a request for an SSH certificate via step-ca.
type SSHCACertRequest struct {
	Node      string   `json:"node,omitempty"`
	Namespace string   `json:"namespace,omitempty"`
	Logins    []string `json:"logins,omitempty"`
	TTL       string   `json:"ttl,omitempty"`
}

// SSHCACertResponse represents the response from the step-ca SSH certificate endpoint.
type SSHCACertResponse struct {
	Username   string `json:"username"`
	PrivateKey string `json:"private_key"` // Base64-encoded SSH private key
	Cert       string `json:"cert"`        // Base64-encoded SSH certificate
	ExpiresAt  string `json:"expires_at"`
	Serial     string `json:"serial"`
	CAMode     string `json:"ca_mode"` // "stepca"
}

// RequestSSHCACert requests an SSH certificate from the step-ca Certificate Authority.
func (c *Client) RequestSSHCACert(req SSHCACertRequest) (*SSHCACertResponse, error) {
	resp, err := c.doRequest("POST", "/api/v1/sshca/cert", req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("failed to get SSH CA certificate (status %d): %s", resp.StatusCode, string(body))
	}

	var result SSHCACertResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode SSH CA cert response: %w", err)
	}

	return &result, nil
}

// MeResponse represents the response from GET /auth/me
type MeResponse struct {
	Sub      string `json:"sub"`
	Email    string `json:"email"`
	Username string `json:"username"`
	Phone    string `json:"phone"`
	Name     string `json:"name"`
	Active   bool   `json:"active"`
	Role     string `json:"role"`
}

// GetMe fetches the current user profile (including role) from the API server.
func (c *Client) GetMe() (*MeResponse, error) {
	resp, err := c.doRequest("GET", "/api/v1/auth/me", nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("failed to get user info (status %d): %s", resp.StatusCode, string(body))
	}

	var result MeResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return &result, nil
}

// Logout performs server-side logout
func (c *Client) Logout(accessToken, refreshToken, sessionToken, clientId string) error {
	req := map[string]string{
		"access_token":  accessToken,
		"refresh_token": refreshToken,
		"session_token": sessionToken,
		"client_id":     clientId,
	}

	resp, err := c.doRequest("POST", "/api/v1/auth/logout", req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("failed to logout (status %d): %s", resp.StatusCode, string(body))
	}

	return nil
}
