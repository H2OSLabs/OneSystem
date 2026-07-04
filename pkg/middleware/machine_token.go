package middleware

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/h2os/onesystem/pkg/db"
)

// MachineTokenAuth returns a middleware that authenticates requests using Machine Token.
// It looks for "Authorization: MachineToken <token>" header and resolves the associated resource.
// If the header is not a MachineToken, it passes through to the next middleware (e.g., Bearer token auth).
func MachineTokenAuth(repo *db.ResourceRepository) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")

		// Only handle MachineToken auth, pass through others
		if !strings.HasPrefix(header, "MachineToken ") {
			c.Next()
			return
		}

		token := strings.TrimPrefix(header, "MachineToken ")
		if token == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "empty machine token"})
			return
		}

		// Find resource with this machine token in status
		resource, err := repo.FindByMachineToken(token)
		if err != nil || resource == nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid machine token"})
			return
		}

		// Set context values for handlers
		c.Set("machine_token", token)
		c.Set("agent_resource_id", resource.ID)
		c.Set("agent_resource_name", resource.GetName())
		c.Set("agent_namespace", resource.GetNamespace())
		c.Set("auth_type", "machine_token")

		c.Next()
	}
}

// BootstrapTokenAuth returns a middleware that authenticates agent registration requests.
// It looks for "Authorization: BootstrapToken <token>" header.
func BootstrapTokenAuth(repo *db.ResourceRepository) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")

		if !strings.HasPrefix(header, "BootstrapToken ") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "bootstrap token required"})
			return
		}

		token := strings.TrimPrefix(header, "BootstrapToken ")
		if token == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "empty bootstrap token"})
			return
		}

		// Find AgentToken resource with this token
		tokenResource, err := repo.FindAgentBootstrapToken(token)
		if err != nil || tokenResource == nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired bootstrap token"})
			return
		}

		// Check token expiry
		if tokenResource.Spec != nil {
			if expiresAt, ok := tokenResource.Spec["expiresAt"].(string); ok {
				if t, err := time.Parse(time.RFC3339, expiresAt); err == nil && t.Before(time.Now()) {
					c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "bootstrap token expired"})
					return
				}
			}
		}

		// Set context
		c.Set("bootstrap_token", token)
		c.Set("bootstrap_token_resource", tokenResource)
		c.Set("auth_type", "bootstrap_token")

		c.Next()
	}
}
