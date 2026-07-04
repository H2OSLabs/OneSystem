package handlers

import (
	"encoding/base64"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/h2os/onesystem/pkg/teleport"
)

// SSHHandler handles SSH certificate-related requests.
type SSHHandler struct {
	teleportClient *teleport.Client
}

// SSHCertRequest represents a request for an SSH certificate.
type SSHCertRequest struct {
	Node   string   `json:"node"`   // Optional: target node name (for audit)
	Logins []string `json:"logins"` // Optional: requested OS logins (e.g., ["root", "ubuntu"])
	TTL    string   `json:"ttl"`    // Optional: certificate TTL (default: 8h)
}

// SSHCertResponse is the response containing the generated certificate.
type SSHCertResponse struct {
	Username   string    `json:"username"`
	PrivateKey string    `json:"private_key"` // Base64-encoded SSH private key
	Cert       string    `json:"cert"`        // Base64-encoded SSH certificate
	ExpiresAt  time.Time `json:"expires_at"`
	ProxyAddr  string    `json:"proxy_addr"` // Teleport proxy address
}

// NewSSHHandler creates a new SSH handler.
func NewSSHHandler(tc *teleport.Client) *SSHHandler {
	return &SSHHandler{
		teleportClient: tc,
	}
}

// GenerateCert handles POST /api/v1/ssh/cert
// It generates an SSH certificate for the authenticated user.
// The response includes both the private key and certificate so the CLI
// can use them for direct SSH connections to Teleport nodes.
func (h *SSHHandler) GenerateCert(c *gin.Context) {
	// Get user info from context (set by auth middleware)
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	// Parse request
	var req SSHCertRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		// Allow empty body (use defaults)
		req = SSHCertRequest{}
	}

	// Parse TTL
	ttl := 8 * time.Hour
	if req.TTL != "" {
		parsed, err := time.ParseDuration(req.TTL)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid TTL format (use e.g. '8h', '1h30m')"})
			return
		}
		ttl = parsed
	}

	// Generate certificate via Teleport API
	username := userID.(string)
	cert, err := h.teleportClient.GenerateUserCert(c.Request.Context(), username, req.Logins, ttl)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "failed to generate certificate",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, SSHCertResponse{
		Username:   cert.Username,
		PrivateKey: base64.StdEncoding.EncodeToString(cert.PrivateKey),
		Cert:       base64.StdEncoding.EncodeToString(cert.SSHCert),
		ExpiresAt:  cert.ExpiresAt,
		ProxyAddr:  h.teleportClient.GetProxyAddr(),
	})
}

// HealthCheck checks if Teleport is reachable.
func (h *SSHHandler) HealthCheck(c *gin.Context) {
	if h.teleportClient == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"status": "unavailable",
			"error":  "teleport client not initialized",
		})
		return
	}

	if err := h.teleportClient.Ping(c.Request.Context()); err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"status": "unavailable",
			"error":  err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}
