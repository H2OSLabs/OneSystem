package handlers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/h2os/onesystem/pkg/db"
	"github.com/h2os/onesystem/pkg/eventbus"
	"github.com/h2os/onesystem/pkg/models"
	"github.com/h2os/onesystem/pkg/sshca"
)

// AgentHandler handles Agent API endpoints.
type AgentHandler struct {
	repo      *db.ResourceRepository
	nsRepo    *db.NamespaceRepository
	bus       eventbus.Bus
	ca        sshca.CertAuthority // may be nil if step-ca not configured
	taskStore *AgentTaskStore
}

// NewAgentHandler creates a new AgentHandler.
func NewAgentHandler(repo *db.ResourceRepository, nsRepo *db.NamespaceRepository, bus eventbus.Bus, ca sshca.CertAuthority) *AgentHandler {
	return &AgentHandler{
		repo:      repo,
		nsRepo:    nsRepo,
		bus:       bus,
		ca:        ca,
		taskStore: NewAgentTaskStore(),
	}
}

// GetTaskStore returns the task store for external use (e.g., SSHCAHandler).
func (h *AgentHandler) GetTaskStore() *AgentTaskStore {
	return h.taskStore
}

// StartHeartbeatMonitor runs a background goroutine that checks for stale agent heartbeats.
// Nodes with label agent=true that haven't sent a heartbeat in 3 minutes are marked unreachable.
func (h *AgentHandler) StartHeartbeatMonitor(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(60 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				h.checkHeartbeatTimeouts()
			case <-ctx.Done():
				return
			}
		}
	}()
	log.Println("[agent] Heartbeat monitor started (interval: 60s, timeout: 3m)")
}

func (h *AgentHandler) checkHeartbeatTimeouts() {
	// Query all BareMetalServer resources with label agent=true
	result, err := h.repo.List("BareMetalServer", map[string]interface{}{"agent": "true"}, 1, 1000)
	if err != nil {
		log.Printf("[agent] Heartbeat monitor: failed to list agent nodes: %v", err)
		return
	}

	threshold := time.Now().UTC().Add(-3 * time.Minute)
	for _, res := range result.Items {
		if res.Status == nil {
			continue
		}

		// Skip nodes already marked unreachable
		phase, _ := res.Status["phase"].(string)
		if phase == "unreachable" {
			continue
		}

		// Parse lastHeartbeat timestamp
		lastHBStr, _ := res.Status["lastHeartbeat"].(string)
		if lastHBStr == "" {
			continue
		}
		lastHB, err := time.Parse(time.RFC3339, lastHBStr)
		if err != nil {
			continue
		}

		if lastHB.Before(threshold) {
			res.Status["phase"] = "unreachable"
			if err := h.repo.Update(&res); err != nil {
				log.Printf("[agent] Heartbeat monitor: failed to mark %s unreachable: %v", res.GetName(), err)
			} else {
				log.Printf("[agent] Heartbeat monitor: node %s marked unreachable (last heartbeat: %s)", res.GetName(), lastHBStr)
			}
		}
	}
}

// --- Registration ---

type agentRegisterRequest struct {
	Hostname  string                 `json:"hostname"`
	Namespace string                 `json:"namespace"`
	Hardware  map[string]interface{} `json:"hardware"`
}

// Register handles POST /api/v1/agent/register
func (h *AgentHandler) Register(c *gin.Context) {
	var req agentRegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	if req.Hostname == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "hostname is required"})
		return
	}

	// Get bootstrap token info from context (set by BootstrapTokenAuth middleware)
	tokenResource, _ := c.Get("bootstrap_token_resource")
	btResource, _ := tokenResource.(*models.Resource)

	// Determine namespace from request or bootstrap token
	namespace := req.Namespace
	if namespace == "" && btResource != nil {
		if spec := btResource.Spec; spec != nil {
			if ns, ok := spec["namespace"].(string); ok {
				namespace = ns
			}
		}
	}
	if namespace == "" {
		namespace = "default"
	}

	// Determine owner from bootstrap token
	owner := ""
	if btResource != nil {
		owner = btResource.GetOwner()
	}

	// Generate machine token
	machineToken, err := generateToken(32)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to generate machine token"})
		return
	}

	// Build resource spec from hardware info
	spec := models.JSONB{
		"hostname": req.Hostname,
		"sshPort":  22,
		"user":     "root",
		"agent": map[string]interface{}{
			"version":   "0.1.0",
			"machineId": req.Hardware["machine_id"],
		},
	}
	if ips, ok := req.Hardware["ips"].([]interface{}); ok && len(ips) > 0 {
		if ip, ok := ips[0].(string); ok {
			spec["hostname"] = ip
		}
	}

	// Build labels
	labels := map[string]interface{}{
		"sshca": "true",
		"agent": "true",
	}
	if os, ok := req.Hardware["os"].(string); ok {
		labels["os"] = os
	}
	if arch, ok := req.Hardware["arch"].(string); ok {
		labels["arch"] = arch
	}
	if gpu, ok := req.Hardware["gpu"].(string); ok && gpu != "" {
		labels["gpu"] = gpu
	}

	// Create or update BareMetalServer resource
	resourceID := uuid.New().String()
	resource := &models.Resource{
		ID:         resourceID,
		APIVersion: "v1",
		Kind:       "BareMetalServer",
		Metadata: models.JSONB{
			"name":      req.Hostname,
			"namespace": namespace,
			"owner":     owner,
			"labels":    labels,
		},
		Spec: spec,
		Status: models.JSONB{
			"phase":        "running",
			"machineToken": machineToken,
			"hardware":     req.Hardware,
			"lastHeartbeat": time.Now().UTC().Format(time.RFC3339),
		},
	}

	// Check if already exists (by hostname in namespace)
	existing, err := h.repo.GetByKindAndName("BareMetalServer", req.Hostname, namespace)
	if err == nil && existing != nil {
		// Update existing resource
		existing.Spec = resource.Spec
		existing.Status = resource.Status
		existing.Metadata["labels"] = labels
		if err := h.repo.Update(existing); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update resource"})
			return
		}
		resourceID = existing.ID
		log.Printf("[agent] Re-registered node: %s (namespace: %s)", req.Hostname, namespace)
	} else {
		// Create new resource
		if err := h.repo.Create(resource); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create resource: " + err.Error()})
			return
		}
		log.Printf("[agent] Registered new node: %s (namespace: %s)", req.Hostname, namespace)
	}

	// Mark bootstrap token as used
	if btResource != nil {
		h.repo.MarkBootstrapTokenUsed(btResource.ID)
	}

	// Publish event
	if h.bus != nil {
		h.bus.Publish(c.Request.Context(), "resource.created", resource)
	}

	// Get CA public key for the agent
	caPublicKey := ""
	caURL := ""
	caFingerprint := ""
	if h.ca != nil {
		roots, err := h.ca.GetCARoots(c.Request.Context())
		if err == nil && roots != nil {
			caPublicKey = string(roots.UserCAPublicKey)
		}
	}

	c.JSON(http.StatusCreated, gin.H{
		"machine_token":  machineToken,
		"resource_id":    resourceID,
		"ca_public_key":  caPublicKey,
		"ca_url":         caURL,
		"ca_fingerprint": caFingerprint,
	})
}

// --- Heartbeat ---

type heartbeatRequest struct {
	Status map[string]interface{} `json:"status"`
}

// Heartbeat handles POST /api/v1/agent/heartbeat
func (h *AgentHandler) Heartbeat(c *gin.Context) {
	resourceID, _ := c.Get("agent_resource_id")
	resID, _ := resourceID.(string)

	var req heartbeatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	// Update resource status
	var resource models.Resource
	if err := h.repo.GormDB().Where("id = ?", resID).First(&resource).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "resource not found"})
		return
	}

	// Merge heartbeat status into resource status
	if resource.Status == nil {
		resource.Status = models.JSONB{}
	}
	for k, v := range req.Status {
		resource.Status[k] = v
	}
	resource.Status["lastHeartbeat"] = time.Now().UTC().Format(time.RFC3339)

	if err := h.repo.Update(&resource); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update status"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

// --- Tasks ---

// GetTasks handles GET /api/v1/agent/tasks
func (h *AgentHandler) GetTasks(c *gin.Context) {
	resourceName, _ := c.Get("agent_resource_name")
	name, _ := resourceName.(string)

	tasks := h.taskStore.GetPendingTasks(name)
	c.JSON(http.StatusOK, gin.H{"tasks": tasks})
}

// CompleteTask handles POST /api/v1/agent/tasks/:id/complete
func (h *AgentHandler) CompleteTask(c *gin.Context) {
	taskID := c.Param("id")

	var req struct {
		Status  string `json:"status"`
		Message string `json:"message"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	h.taskStore.CompleteTask(taskID, req.Status, req.Message)
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

// --- Session Upload (agent-authenticated) ---

// UploadSession handles POST /api/v1/agent/sessions
// Proxies the multipart upload to the SSHSessionHandler using machine token auth.
func (h *AgentHandler) UploadSession(c *gin.Context) {
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "file field required"})
		return
	}
	defer file.Close()

	node := c.PostForm("node")
	if node == "" {
		resourceName, _ := c.Get("agent_resource_name")
		node, _ = resourceName.(string)
	}
	if node == "" {
		node = "unknown"
	}

	// Read file content
	data, err := io.ReadAll(file)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to read file"})
		return
	}

	// Determine namespace from agent resource
	namespace := "default"
	resourceID, _ := c.Get("agent_resource_id")
	if resID, ok := resourceID.(string); ok {
		var resource models.Resource
		if err := h.repo.GormDB().Where("id = ?", resID).First(&resource).Error; err == nil {
			namespace = resource.GetNamespace()
		}
	}

	log.Printf("[agent] Session upload from node %s: %s (%d bytes)", node, header.Filename, len(data))

	// Store as a Resource of kind "SessionRecording" for simplicity
	resource := &models.Resource{
		ID:         uuid.New().String(),
		APIVersion: "v1",
		Kind:       "SessionRecording",
		Metadata: models.JSONB{
			"name":      header.Filename,
			"namespace": namespace,
			"labels": map[string]interface{}{
				"node": node,
			},
		},
		Spec: models.JSONB{
			"node":     node,
			"filename": header.Filename,
			"size":     len(data),
		},
		Status: models.JSONB{
			"phase":      "uploaded",
			"uploadedAt": time.Now().UTC().Format(time.RFC3339),
		},
		Data: models.JSONB{
			"content": string(data),
		},
	}

	if err := h.repo.Create(resource); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to store session"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"id": resource.ID, "status": "uploaded"})
}

// --- Host Certificate Signing ---

type hostCertRequest struct {
	PublicKey string   `json:"public_key"`
	Hostnames []string `json:"hostnames"`
}

// SignHostCert handles POST /api/v1/agent/host-cert (MachineToken auth)
func (h *AgentHandler) SignHostCert(c *gin.Context) {
	if h.ca == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "SSH CA not configured"})
		return
	}

	var req hostCertRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	if req.PublicKey == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "public_key is required"})
		return
	}
	if len(req.Hostnames) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "hostnames is required"})
		return
	}

	// Sign the host certificate via step-ca
	certResp, err := h.ca.SignHostCert(c.Request.Context(), sshca.HostCertRequest{
		PublicKey: []byte(req.PublicKey),
		Hostnames: req.Hostnames,
		TTL:       30 * 24 * time.Hour, // 30 days
	})
	if err != nil {
		log.Printf("[agent] Host cert signing failed: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to sign host certificate: " + err.Error()})
		return
	}

	resourceName, _ := c.Get("agent_resource_name")
	log.Printf("[agent] Signed host certificate for node %v (hostnames: %v)", resourceName, req.Hostnames)

	c.JSON(http.StatusOK, gin.H{
		"certificate": string(certResp.Certificate),
		"expires_at":  certResp.ExpiresAt.Format(time.RFC3339),
	})
}

// --- Remote Command Execution ---

type execCommandRequest struct {
	Command string `json:"command"`
	Timeout string `json:"timeout,omitempty"` // e.g. "30s"
}

// ExecCommand handles POST /api/v1/agent/:node/exec (Bearer token auth)
func (h *AgentHandler) ExecCommand(c *gin.Context) {
	nodeName := c.Param("node")
	if nodeName == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "node name is required"})
		return
	}

	var req execCommandRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	if req.Command == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "command is required"})
		return
	}

	// Build task params
	params := map[string]string{
		"command": req.Command,
	}
	if req.Timeout != "" {
		params["timeout"] = req.Timeout
	}

	// Dispatch the task to the agent
	taskID := h.taskStore.AddTask(nodeName, "exec_command", params)

	// Wait for the agent to complete the task (up to 10 seconds)
	completed := h.taskStore.WaitForTask(taskID, 10*time.Second)
	if !completed {
		c.JSON(http.StatusGatewayTimeout, gin.H{
			"error":   "agent did not respond in time",
			"task_id": taskID,
		})
		return
	}

	// Get the task result
	task := h.taskStore.GetTaskByID(taskID)
	if task == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "task result not found"})
		return
	}

	statusCode := http.StatusOK
	if task.Status == "failed" {
		statusCode = http.StatusUnprocessableEntity
	}

	c.JSON(statusCode, gin.H{
		"task_id": taskID,
		"status":  task.Status,
		"output":  task.Message,
	})
}

// --- Bootstrap Token Management ---

// CreateBootstrapToken handles POST /api/v1/agent/tokens (authenticated, admin/owner)
func (h *AgentHandler) CreateBootstrapToken(c *gin.Context) {
	userID, _ := c.Get("user_id")

	var req struct {
		Namespace string `json:"namespace"`
		TTL       string `json:"ttl"` // e.g. "1h", "24h"
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		req.TTL = "1h"
	}
	if req.TTL == "" {
		req.TTL = "1h"
	}

	ttl, err := time.ParseDuration(req.TTL)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid TTL format"})
		return
	}

	token, err := generateToken(24)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to generate token"})
		return
	}
	token = "onesystem-bt-" + token

	// Store as AgentToken resource
	resource := &models.Resource{
		ID:         uuid.New().String(),
		APIVersion: "v1",
		Kind:       "AgentToken",
		Metadata: models.JSONB{
			"name":      "bt-" + token[14:22],
			"namespace": req.Namespace,
			"owner":     userID,
		},
		Spec: models.JSONB{
			"token":     token,
			"namespace": req.Namespace,
			"used":      "false",
			"expiresAt": time.Now().Add(ttl).UTC().Format(time.RFC3339),
		},
	}

	if err := h.repo.Create(resource); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create token"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"token":      token,
		"expires_at": time.Now().Add(ttl).UTC().Format(time.RFC3339),
		"namespace":  req.Namespace,
	})
}

// --- Agent Task Store (in-memory) ---

// AgentTask represents a task for an agent to execute.
type AgentTask struct {
	ID        string            `json:"id"`
	Type      string            `json:"type"`
	Params    map[string]string `json:"params"`
	CreatedAt time.Time         `json:"created_at"`
	Status    string            `json:"status"` // pending, completed, failed
	Message   string            `json:"message,omitempty"`
}

// AgentTaskStore is an in-memory task queue keyed by node name.
type AgentTaskStore struct {
	mu    sync.Mutex
	tasks map[string][]AgentTask // node name → tasks
}

// NewAgentTaskStore creates a new task store.
func NewAgentTaskStore() *AgentTaskStore {
	return &AgentTaskStore{
		tasks: make(map[string][]AgentTask),
	}
}

// AddTask adds a task for a specific node.
func (s *AgentTaskStore) AddTask(nodeName string, taskType string, params map[string]string) string {
	s.mu.Lock()
	defer s.mu.Unlock()

	taskID, _ := generateToken(8)
	task := AgentTask{
		ID:        taskID,
		Type:      taskType,
		Params:    params,
		CreatedAt: time.Now(),
		Status:    "pending",
	}
	s.tasks[nodeName] = append(s.tasks[nodeName], task)
	return taskID
}

// GetPendingTasks returns pending tasks for a node and marks them as dispatched.
// Dispatched tasks remain in the store so CompleteTask and WaitForTask can find them.
func (s *AgentTaskStore) GetPendingTasks(nodeName string) []AgentTask {
	s.mu.Lock()
	defer s.mu.Unlock()

	tasks := s.tasks[nodeName]
	var pending []AgentTask
	for i, t := range tasks {
		if t.Status == "pending" {
			pending = append(pending, t)
			s.tasks[nodeName][i].Status = "dispatched"
		}
	}
	return pending
}

// CompleteTask marks a task as completed.
func (s *AgentTaskStore) CompleteTask(taskID, status, message string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for nodeName, tasks := range s.tasks {
		for i, t := range tasks {
			if t.ID == taskID {
				s.tasks[nodeName][i].Status = status
				s.tasks[nodeName][i].Message = message
				return
			}
		}
	}
}

// GetTaskByID returns a task by ID, or nil if not found.
func (s *AgentTaskStore) GetTaskByID(taskID string) *AgentTask {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, tasks := range s.tasks {
		for _, t := range tasks {
			if t.ID == taskID {
				return &t
			}
		}
	}
	return nil
}

// WaitForTask blocks until a task is completed or timeout.
func (s *AgentTaskStore) WaitForTask(taskID string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		s.mu.Lock()
		for _, tasks := range s.tasks {
			for _, t := range tasks {
				if t.ID == taskID && (t.Status == "completed" || t.Status == "failed") {
					s.mu.Unlock()
					return true
				}
			}
		}
		s.mu.Unlock()
		time.Sleep(200 * time.Millisecond)
	}
	return false
}

func generateToken(length int) (string, error) {
	b := make([]byte, length)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
