package handlers

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/h2os/onesystem/pkg/db"
	"github.com/h2os/onesystem/pkg/sshca"
)

// SSHCAHandler handles step-ca SSH certificate requests.
// Coexists with SSHHandler (Teleport) on separate routes.
type SSHCAHandler struct {
	ca        sshca.CertAuthority
	nsRepo    *db.NamespaceRepository
	repo      *db.ResourceRepository
	taskStore *AgentTaskStore // may be nil
}

// SSHCACertRequest represents a request for an SSH certificate via step-ca.
type SSHCACertRequest struct {
	Node      string   `json:"node,omitempty"`      // Optional: target node (for audit + principal resolution)
	Namespace string   `json:"namespace,omitempty"`  // Optional: namespace (for principal resolution)
	Logins    []string `json:"logins,omitempty"`     // Optional: additional OS usernames
	TTL       string   `json:"ttl,omitempty"`        // Optional: duration (default: 8h, max: 24h)
}

// SSHCACertResponse is the response containing the generated certificate.
type SSHCACertResponse struct {
	Username   string    `json:"username"`
	PrivateKey string    `json:"private_key"` // Base64-encoded SSH private key
	Cert       string    `json:"cert"`        // Base64-encoded SSH certificate
	ExpiresAt  time.Time `json:"expires_at"`
	Serial     string    `json:"serial"`
	CAMode     string    `json:"ca_mode"` // Always "stepca"
}

// NewSSHCAHandler creates a new SSH CA handler.
func NewSSHCAHandler(ca sshca.CertAuthority, nsRepo *db.NamespaceRepository, repo *db.ResourceRepository) *SSHCAHandler {
	return &SSHCAHandler{ca: ca, nsRepo: nsRepo, repo: repo}
}

// SetTaskStore sets the agent task store for user creation on cert signing.
func (h *SSHCAHandler) SetTaskStore(ts *AgentTaskStore) {
	h.taskStore = ts
}

// GetCA returns the underlying CertAuthority for use by other handlers (e.g., AgentHandler).
func (h *SSHCAHandler) GetCA() sshca.CertAuthority {
	return h.ca
}

// GenerateCert handles POST /api/v1/sshca/cert
// It generates an SSH user certificate via step-ca for the authenticated user.
func (h *SSHCAHandler) GenerateCert(c *gin.Context) {
	// Get user info from auth middleware
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	username := userID.(string)

	// Parse request
	var req SSHCACertRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		req = SSHCACertRequest{}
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

	// Build principals from namespace membership
	principals := h.resolvePrincipals(username, req.Node, req.Namespace)

	// Append additional logins
	for _, login := range req.Logins {
		login = strings.TrimSpace(login)
		if login != "" {
			principals = append(principals, login)
		}
	}

	// Deduplicate
	principals = dedup(principals)

	// Sign certificate
	certResp, err := h.ca.SignUserCert(c.Request.Context(), sshca.UserCertRequest{
		Username:   username,
		Principals: principals,
		TTL:        ttl,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "failed to generate certificate",
			"details": err.Error(),
		})
		return
	}

	// Dispatch ensure_user tasks to agent if node is specified
	if h.taskStore != nil && req.Node != "" {
		for _, login := range req.Logins {
			login = strings.TrimSpace(login)
			if login != "" && login != "root" {
				h.taskStore.AddTask(req.Node, "ensure_user", map[string]string{"username": login})
			}
		}
	}

	c.JSON(http.StatusOK, SSHCACertResponse{
		Username:   username,
		PrivateKey: base64.StdEncoding.EncodeToString(certResp.PrivateKey),
		Cert:       base64.StdEncoding.EncodeToString(certResp.Certificate),
		ExpiresAt:  certResp.ExpiresAt,
		Serial:     certResp.Serial,
		CAMode:     "stepca",
	})
}

// HealthCheck handles GET /api/v1/sshca/health
func (h *SSHCAHandler) HealthCheck(c *gin.Context) {
	if err := h.ca.Ping(c.Request.Context()); err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"status": "unavailable",
			"error":  err.Error(),
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok", "ca_mode": "stepca"})
}

// GetCAKeys handles GET /api/v1/sshca/ca-keys
// Returns the CA public keys for node sshd configuration.
func (h *SSHCAHandler) GetCAKeys(c *gin.Context) {
	roots, err := h.ca.GetCARoots(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "failed to get CA keys",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"user_ca_public_key": string(roots.UserCAPublicKey),
		"host_ca_public_key": string(roots.HostCAPublicKey),
	})
}

// GetPrincipals handles GET /api/v1/sshca/principals/:login
// Called by node AuthorizedPrincipalsCommand to determine allowed principals.
// Authenticated via MachineToken (or Bearer token for admin use).
func (h *SSHCAHandler) GetPrincipals(c *gin.Context) {
	login := c.Param("login")
	nodeName := c.Query("node")

	if login == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "login parameter required"})
		return
	}

	// Determine namespace from node
	var namespace string
	if nodeName != "" {
		namespace = h.resolveNodeNamespace(nodeName)
	}

	var principals []string

	if namespace != "" {
		// Get all members of this namespace and their roles
		members, err := h.nsRepo.ListNamespaceMembers(namespace)
		if err == nil {
			for _, m := range members {
				principals = append(principals, m.UserID)
				principals = append(principals, fmt.Sprintf("ns-%s-%s", namespace, m.Role))
			}
		}
	}

	// Always allow the login name itself (for direct username match)
	principals = append(principals, login)
	principals = dedup(principals)

	// Return as comma-separated for easy shell consumption
	c.String(http.StatusOK, strings.Join(principals, ","))
}

// --- Internal helpers ---

// resolvePrincipals builds the principal list based on user's namespace memberships.
func (h *SSHCAHandler) resolvePrincipals(username, node, namespace string) []string {
	principals := []string{username}

	// If namespace specified, use it directly
	if namespace != "" {
		role, err := h.nsRepo.GetMemberRole(username, namespace)
		if err == nil && role != "" {
			principals = append(principals, fmt.Sprintf("ns-%s-%s", namespace, role))
		}
		return principals
	}

	// If node specified, resolve its namespace
	if node != "" {
		ns := h.resolveNodeNamespace(node)
		if ns != "" {
			role, err := h.nsRepo.GetMemberRole(username, ns)
			if err == nil && role != "" {
				principals = append(principals, fmt.Sprintf("ns-%s-%s", ns, role))
			}
			return principals
		}
	}

	// No node/namespace specified: include all user's namespace memberships
	namespaces, err := h.nsRepo.ListUserNamespaces(username)
	if err == nil {
		for _, ns := range namespaces {
			role, err := h.nsRepo.GetMemberRole(username, ns)
			if err == nil && role != "" {
				principals = append(principals, fmt.Sprintf("ns-%s-%s", ns, role))
			}
		}
	}

	return principals
}

// resolveNodeNamespace finds the namespace of a node resource.
func (h *SSHCAHandler) resolveNodeNamespace(nodeName string) string {
	// Try common resource types that represent SSH-able nodes
	for _, kind := range []string{"BareMetalServer", "VM", "Machine", "HostNode"} {
		res, err := h.repo.GetByKindAndName(kind, nodeName)
		if err == nil && res != nil {
			return res.GetNamespace()
		}
	}
	return ""
}

func dedup(s []string) []string {
	seen := make(map[string]struct{}, len(s))
	result := make([]string, 0, len(s))
	for _, v := range s {
		if _, ok := seen[v]; !ok {
			seen[v] = struct{}{}
			result = append(result, v)
		}
	}
	return result
}
