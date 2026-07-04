package middleware

import (
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/h2os/onesystem/pkg/auth"
	"github.com/h2os/onesystem/pkg/db"
	"github.com/h2os/onesystem/pkg/models"
)

// AuthMiddleware creates a middleware for authentication
type AuthMiddleware struct {
	authClient *auth.Client
	repo       *db.ResourceRepository
}

// NewAuthMiddleware creates a new auth middleware
func NewAuthMiddleware(authClient *auth.Client, repo *db.ResourceRepository) *AuthMiddleware {
	return &AuthMiddleware{
		authClient: authClient,
		repo:       repo,
	}
}

// RequireAuth middleware requires valid authentication
// Supports automatic token refresh if X-Refresh-Token header is provided
func (m *AuthMiddleware) RequireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Extract token from Authorization header
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "missing authorization header"})
			c.Abort()
			return
		}

		// Check Bearer token format
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || parts[0] != "Bearer" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid authorization header format"})
			c.Abort()
			return
		}

		token := parts[1]

		var refreshErr error
		// Verify token with OneAuth
		userInfo, err := m.authClient.VerifyToken(token)
		if err != nil {
			// Check if refresh token is provided
			refreshToken := c.GetHeader("X-Refresh-Token")
			if refreshToken != "" {
				// Attempt to refresh the token
				clientID := c.GetHeader("X-Client-ID")
				var newTokens *auth.TokenResponse
				newTokens, refreshErr = m.authClient.RefreshToken(refreshToken, clientID)
				if refreshErr == nil {
					// Token refresh successful
					// Verify the new access token
					userInfo, err = m.authClient.VerifyToken(newTokens.AccessToken)
					if err == nil {
						// Set new tokens in response headers for client to update
						c.Header("X-New-Access-Token", newTokens.AccessToken)
						if newTokens.RefreshToken != "" {
							c.Header("X-New-Refresh-Token", newTokens.RefreshToken)
						}
						// Continue with the new user info
						goto setUserInfo
					}
				}
			}

			// Token verification failed and refresh failed or not attempted
			log.Printf("[Auth Error] Token verification failed: %v", err)
			if refreshToken != "" && refreshErr != nil {
				log.Printf("[Auth Error] Token refresh also failed: %v", refreshErr)
			}
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired token"})
			c.Abort()
			return
		}

	setUserInfo:
		// Ensure User resource exists
		if err := m.ensureUserExists(userInfo); err != nil {
			log.Printf("Failed to ensure user exists: %v", err)
			// Continue anyway, but log the error
		}

		// Set user info in context
		c.Set("user", userInfo.Username)
		c.Set("user_id", userInfo.Sub)
		c.Set("user_email", userInfo.Email)
		// FIXME: OneAuth v3.6.0 does not return role in UserInfo.
		// Temporary: resolve from hardcoded superadmin list until real RBAC claims are wired.
		c.Set("user_role", resolveUserRole(userInfo.GetPhone()))
		c.Set("user_info", userInfo)

		c.Next()
	}
}

// OptionalAuth middleware allows optional authentication
func (m *AuthMiddleware) OptionalAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.Next()
			return
		}

		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || parts[0] != "Bearer" {
			c.Next()
			return
		}

		token := parts[1]
		userInfo, err := m.authClient.VerifyToken(token)
		if err != nil {
			// Token invalid, but continue without auth
			c.Next()
			return
		}

		// Ensure User resource exists
		if err := m.ensureUserExists(userInfo); err != nil {
			log.Printf("Failed to ensure user exists: %v", err)
		}

		// Set user info in context
		c.Set("user", userInfo.Username)
		c.Set("user_id", userInfo.Sub)
		c.Set("user_email", userInfo.Email)
		// FIXME: Defaulting to "user" as role is missing in API response.
		// Temporary: resolve from hardcoded superadmin list until real RBAC claims are wired.
		c.Set("user_role", resolveUserRole(userInfo.GetPhone()))
		c.Set("user_info", userInfo)

		c.Next()
	}
}

// temporarySuperAdmins lists phone numbers (bare, no country code) that are
// hardcoded as superadmin for testing. Remove once real RBAC claims are wired.
var temporarySuperAdmins = map[string]bool{
	"13814953179": true,
}

// normalizePhone strips leading "+", country code "86", spaces, and dashes,
// returning bare digits (e.g. "+86-138-1495-3179" → "13814953179").
func normalizePhone(raw string) string {
	// strip all non-digit characters
	var digits []byte
	for i := 0; i < len(raw); i++ {
		if raw[i] >= '0' && raw[i] <= '9' {
			digits = append(digits, raw[i])
		}
	}
	s := string(digits)
	// strip leading country code "86" for Chinese numbers
	if strings.HasPrefix(s, "86") && len(s) == 13 {
		s = s[2:]
	}
	return s
}

// resolveUserRole determines the user role based on phone number.
// Temporary: checks against hardcoded superadmin list until real RBAC is implemented.
func resolveUserRole(phone string) string {
	if temporarySuperAdmins[normalizePhone(phone)] {
		return "superadmin"
	}
	return "user"
}

// ensureUserExists checks if a User resource exists and creates it if not (JIT provisioning)
func (m *AuthMiddleware) ensureUserExists(userInfo *auth.UserInfo) error {
	if userInfo.Username == "" {
		return fmt.Errorf("empty username")
	}

	if m.repo == nil {
		return nil // Repository not initialized (e.g. in tests if not mocked)
	}

	exists, err := m.repo.CheckExists("User", userInfo.Username)
	if err != nil {
		return fmt.Errorf("failed to check check existence: %w", err)
	}

	if exists {
		return nil
	}

	// Create new User resource
	userResource := &models.Resource{
		Kind: "User",
		Metadata: map[string]interface{}{
			"name":       userInfo.Username,
			"owner":      userInfo.Sub, // Use OneAuth UUID as owner
			"created_at": time.Now(),
			"updated_at": time.Now(),
		},
		Spec: map[string]interface{}{
			"email":      userInfo.Email,
			"phone":      userInfo.GetPhone(),
			"oneauth_id": userInfo.Sub,
			"role":       "user", // Default role
			"status":     "active",
		},
	}

	if err := m.repo.Create(userResource); err != nil {
		return fmt.Errorf("failed to create user resource: %w", err)
	}

	log.Printf("Created new User resource: %s", userInfo.Username)
	return nil
}

// RequireRole middleware requires specific role
// According to MVP 3.4 RBAC: SuperAdmin has global permissions, Admin has group permissions
func (m *AuthMiddleware) RequireRole(role string) gin.HandlerFunc {
	return func(c *gin.Context) {
		userRole, exists := c.Get("user_role")
		if !exists {
			c.JSON(http.StatusForbidden, gin.H{"error": "user role not found"})
			c.Abort()
			return
		}

		// SuperAdmin can access everything
		if userRole == "superadmin" {
			c.Next()
			return
		}

		// Admin can access admin and user level resources
		if userRole == "admin" && (role == "admin" || role == "user") {
			c.Next()
			return
		}

		// Check exact role match
		if userRole != role {
			c.JSON(http.StatusForbidden, gin.H{"error": "insufficient permissions"})
			c.Abort()
			return
		}

		c.Next()
	}
}

// CheckOwnership middleware checks if user owns the resource
// According to MVP 3.4 RBAC: SuperAdmin and Admin can access all resources, User can only access owned resources
func CheckOwnership() gin.HandlerFunc {
	return func(c *gin.Context) {
		_, exists := c.Get("user")
		if !exists {
			c.JSON(http.StatusForbidden, gin.H{"error": "user not authenticated"})
			c.Abort()
			return
		}

		// Get resource owner from context (should be set by handler)
		resourceOwner, exists := c.Get("resource_owner")
		if !exists {
			// If no resource owner, allow (for creation)
			c.Next()
			return
		}

		userRole, _ := c.Get("user_role")

		// SuperAdmin and Admin can access everything
		if userRole == "superadmin" || userRole == "admin" {
			c.Next()
			return
		}

		// Check if user owns the resource using OneAuth UUID
		userIDVal, exists := c.Get("user_id")
		if !exists {
			log.Printf("[AuthDebug] user_id not found in context")
			c.JSON(http.StatusForbidden, gin.H{"error": "user_id not found"})
			c.Abort()
			return
		}
		userID := userIDVal.(string)

		if userID != resourceOwner {
			log.Printf("[AuthDebug] Permission Denied: UserID[%s] != Owner[%s]", userID, resourceOwner)
			c.JSON(http.StatusForbidden, gin.H{"error": "you don't have permission to access this resource"})
			c.Abort()
			return
		}

		c.Next()
	}
}
