package agent

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// APIClient communicates with the OneSystem API Server.
type APIClient struct {
	baseURL    string
	token      string // Machine Token or Bootstrap Token
	tokenType  string // "MachineToken" or "BootstrapToken"
	httpClient *http.Client
}

// NewAPIClient creates a new API client for the agent.
func NewAPIClient(baseURL, token, tokenType string) *APIClient {
	return &APIClient{
		baseURL:   baseURL,
		token:     token,
		tokenType: tokenType,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{InsecureSkipVerify: false},
			},
		},
	}
}

// RegisterRequest is the payload for POST /api/v1/agent/register.
type RegisterRequest struct {
	Hostname  string        `json:"hostname"`
	Namespace string        `json:"namespace"`
	Hardware  *HardwareInfo `json:"hardware"`
}

// RegisterResponse is the response from POST /api/v1/agent/register.
type RegisterResponse struct {
	MachineToken  string `json:"machine_token"`
	ResourceID    string `json:"resource_id"`
	CAPublicKey   string `json:"ca_public_key"`
	CAURL         string `json:"ca_url"`
	CAFingerprint string `json:"ca_fingerprint"`
}

// Register sends a registration request using a bootstrap token.
func (c *APIClient) Register(req RegisterRequest) (*RegisterResponse, error) {
	body, err := c.doRequest("POST", "/api/v1/agent/register", req)
	if err != nil {
		return nil, err
	}
	var resp RegisterResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("failed to parse register response: %w", err)
	}
	return &resp, nil
}

// HeartbeatRequest is the payload for POST /api/v1/agent/heartbeat.
type HeartbeatRequest struct {
	Status NodeStatus `json:"status"`
}

// NodeStatus contains the current node status metrics.
type NodeStatus struct {
	Phase          string    `json:"phase"`
	CPUPercent     float64   `json:"cpu_percent"`
	MemoryTotalMB  uint64    `json:"memory_total_mb"`
	MemoryUsedMB   uint64    `json:"memory_used_mb"`
	DiskTotalGB    uint64    `json:"disk_total_gb"`
	DiskUsedGB     uint64    `json:"disk_used_gb"`
	LoadAvg        []float64 `json:"load_avg"`
	UptimeSec      uint64    `json:"uptime_seconds"`
	NetworkRxBytes uint64    `json:"network_rx_bytes"`
	NetworkTxBytes uint64    `json:"network_tx_bytes"`
	AgentVersion   string    `json:"agent_version"`
	UsersManaged   []string  `json:"users_managed,omitempty"`
}

// Heartbeat sends a heartbeat to the API server.
func (c *APIClient) Heartbeat(status NodeStatus) error {
	_, err := c.doRequest("POST", "/api/v1/agent/heartbeat", HeartbeatRequest{Status: status})
	return err
}

// Task represents a task from the API server for the agent to execute.
type Task struct {
	ID        string            `json:"id"`
	Type      string            `json:"type"`
	Params    map[string]string `json:"params"`
	CreatedAt time.Time         `json:"created_at"`
}

// TasksResponse is the response from GET /api/v1/agent/tasks.
type TasksResponse struct {
	Tasks []Task `json:"tasks"`
}

// GetTasks fetches pending tasks for this agent.
func (c *APIClient) GetTasks() ([]Task, error) {
	body, err := c.doRequest("GET", "/api/v1/agent/tasks", nil)
	if err != nil {
		return nil, err
	}
	var resp TasksResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("failed to parse tasks response: %w", err)
	}
	return resp.Tasks, nil
}

// CompleteTask reports a task as completed.
func (c *APIClient) CompleteTask(taskID, status, message string) error {
	_, err := c.doRequest("POST", "/api/v1/agent/tasks/"+taskID+"/complete", map[string]string{
		"status":  status,
		"message": message,
	})
	return err
}

// UploadSession uploads a session recording file via multipart form POST.
func (c *APIClient) UploadSession(filePath string) error {
	f, err := os.Open(filePath)
	if err != nil {
		return fmt.Errorf("failed to open session file: %w", err)
	}
	defer f.Close()

	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)

	// Add file field
	part, err := writer.CreateFormFile("file", filepath.Base(filePath))
	if err != nil {
		return fmt.Errorf("failed to create form file: %w", err)
	}
	if _, err := io.Copy(part, f); err != nil {
		return fmt.Errorf("failed to copy file data: %w", err)
	}

	// Add node field (hostname)
	hostname, _ := os.Hostname()
	if err := writer.WriteField("node", hostname); err != nil {
		return fmt.Errorf("failed to write node field: %w", err)
	}
	writer.Close()

	req, err := http.NewRequest("POST", c.baseURL+"/api/v1/agent/sessions", &buf)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Authorization", c.tokenType+" "+c.token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("upload request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(body))
	}
	return nil
}

// SetMachineToken updates the token and type after registration.
func (c *APIClient) SetMachineToken(token string) {
	c.token = token
	c.tokenType = "MachineToken"
}

func (c *APIClient) doRequest(method, path string, payload interface{}) ([]byte, error) {
	var bodyReader io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		bodyReader = bytes.NewReader(data)
	}

	req, err := http.NewRequest(method, c.baseURL+path, bodyReader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", c.tokenType+" "+c.token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(body))
	}
	return body, nil
}
