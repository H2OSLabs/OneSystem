package handlers

import (
	"fmt"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/h2os/onesystem/pkg/auth"
)

// AuthHandler handles authentication-related requests
type AuthHandler struct {
	authClient *auth.Client
}

// NewAuthHandler creates a new auth handler
func NewAuthHandler(authClient *auth.Client) *AuthHandler {
	return &AuthHandler{
		authClient: authClient,
	}
}

// NativeLoginRequest represents a native login request
type NativeLoginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// NativeLogin handles POST /auth/login-native
func (h *AuthHandler) NativeLogin(c *gin.Context) {
	var req NativeLoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request: username and password required"})
		return
	}

	// Call OneAuth native login
	tokenResp, err := h.authClient.NativeLogin(req.Username, req.Password)
	if err != nil {
		log.Printf("[Auth] NativeLogin failed for user=%q: %v", req.Username, err)
		c.JSON(http.StatusUnauthorized, gin.H{"error": fmt.Sprintf("login failed: %v", err)})
		return
	}

	c.JSON(http.StatusOK, tokenResp)
}

// RefreshTokenRequest represents a token refresh request
type RefreshTokenRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
	ClientID     string `json:"client_id"`
}

// RefreshToken handles POST /auth/refresh
func (h *AuthHandler) RefreshToken(c *gin.Context) {
	var req RefreshTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request: refresh_token required"})
		return
	}

	tokenResp, err := h.authClient.RefreshToken(req.RefreshToken, req.ClientID)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "token refresh failed"})
		return
	}

	c.JSON(http.StatusOK, tokenResp)
}

// GetCurrentUser handles GET /auth/me
func (h *AuthHandler) GetCurrentUser(c *gin.Context) {
	// Get user info from context (set by auth middleware)
	userInfo, exists := c.Get("user_info")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "not authenticated"})
		return
	}

	// Build response with role from middleware
	role, _ := c.Get("user_role")
	if role == nil || role == "" {
		role = "user"
	}

	info, ok := userInfo.(*auth.UserInfo)
	if !ok {
		c.JSON(http.StatusOK, userInfo)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"sub":      info.Sub,
		"email":    info.Email,
		"username": info.Username,
		"phone":    info.GetPhone(),
		"name":     info.Name,
		"active":   info.Active,
		"role":     role,
	})
}

// LogoutRequest represents a logout request
type LogoutRequest struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	SessionToken string `json:"session_token"`
	ClientId     string `json:"client_id"`
}

// Logout handles POST /auth/logout
func (h *AuthHandler) Logout(c *gin.Context) {
	var req LogoutRequest
	// Binding is optional because some fields might be empty or in cookies
	if err := c.ShouldBindJSON(&req); err != nil {
		// Just log or ignore, maybe body is empty
	}

	// Try to get session from cookie if not in body
	if req.SessionToken == "" {
		if cookie, err := c.Cookie("ory_kratos_session"); err == nil {
			req.SessionToken = cookie
		}
	}

	// Call client Logout
	err := h.authClient.Logout(req.AccessToken, req.RefreshToken, req.SessionToken, req.ClientId)
	if err != nil {
		// Log error but generally we want to return success to the user so they feel logged out?
		// Doc says 200 OK with warnings if partial.
		// For now, let's return 500 if completely failed, or just 200 with error message?
		// Client code usually wipes local state anyway.
		c.JSON(http.StatusInternalServerError, gin.H{"error": "logout failed", "details": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Logout successful"})
}
