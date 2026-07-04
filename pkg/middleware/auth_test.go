package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func setupTestRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	return gin.New()
}

// Test RequireRole with SuperAdmin
func TestRequireRole_SuperAdmin(t *testing.T) {
	tests := []struct {
		name           string
		userRole       string
		requiredRole   string
		expectedStatus int
	}{
		{
			name:           "superadmin can access admin endpoint",
			userRole:       "superadmin",
			requiredRole:   "admin",
			expectedStatus: http.StatusOK,
		},
		{
			name:           "superadmin can access user endpoint",
			userRole:       "superadmin",
			requiredRole:   "user",
			expectedStatus: http.StatusOK,
		},
		{
			name:           "admin can access admin endpoint",
			userRole:       "admin",
			requiredRole:   "admin",
			expectedStatus: http.StatusOK,
		},
		{
			name:           "admin can access user endpoint",
			userRole:       "admin",
			requiredRole:   "user",
			expectedStatus: http.StatusOK,
		},
		{
			name:           "user cannot access admin endpoint",
			userRole:       "user",
			requiredRole:   "admin",
			expectedStatus: http.StatusForbidden,
		},
		{
			name:           "user can access user endpoint",
			userRole:       "user",
			requiredRole:   "user",
			expectedStatus: http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := setupTestRouter()

			// Middleware that sets user role
			router.Use(func(c *gin.Context) {
				c.Set("user_role", tt.userRole)
				c.Next()
			})

			// Apply RequireRole middleware
			requireRole := &AuthMiddleware{}
			router.GET("/test", requireRole.RequireRole(tt.requiredRole), func(c *gin.Context) {
				c.JSON(http.StatusOK, gin.H{"ok": true})
			})

			req := httptest.NewRequest("GET", "/test", nil)
			w := httptest.NewRecorder()

			router.ServeHTTP(w, req)

			assert.Equal(t, tt.expectedStatus, w.Code)
		})
	}
}

// Test RequireRole without user_role in context
func TestRequireRole_NoRole(t *testing.T) {
	router := setupTestRouter()

	middleware := &AuthMiddleware{}
	router.GET("/test", middleware.RequireRole("admin"), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req := httptest.NewRequest("GET", "/test", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Contains(t, w.Body.String(), "user role not found")
}

// Test CheckOwnership with owner
func TestCheckOwnership_Owner(t *testing.T) {
	router := setupTestRouter()
	router.Use(func(c *gin.Context) {
		c.Set("user", "user1")
		c.Set("user_id", "uid-user1")
		c.Set("user_role", "user")
		c.Set("resource_owner", "uid-user1")
		c.Next()
	})
	router.GET("/test", CheckOwnership(), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req := httptest.NewRequest("GET", "/test", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
}

// Test CheckOwnership with non-owner
func TestCheckOwnership_NonOwner(t *testing.T) {
	router := setupTestRouter()
	router.Use(func(c *gin.Context) {
		c.Set("user", "user1")
		c.Set("user_id", "uid-user1")
		c.Set("user_role", "user")
		c.Set("resource_owner", "uid-user2") // Different owner
		c.Next()
	})
	router.GET("/test", CheckOwnership(), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req := httptest.NewRequest("GET", "/test", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Contains(t, w.Body.String(), "you don't have permission")
}

// Test CheckOwnership with admin
func TestCheckOwnership_Admin(t *testing.T) {
	router := setupTestRouter()
	router.Use(func(c *gin.Context) {
		c.Set("user", "admin1")
		c.Set("user_id", "uid-admin1")
		c.Set("user_role", "admin")
		c.Set("resource_owner", "uid-user1") // Different owner
		c.Next()
	})
	router.GET("/test", CheckOwnership(), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req := httptest.NewRequest("GET", "/test", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
}

// Test CheckOwnership with superadmin
func TestCheckOwnership_SuperAdmin(t *testing.T) {
	router := setupTestRouter()
	router.Use(func(c *gin.Context) {
		c.Set("user", "superadmin1")
		c.Set("user_id", "uid-superadmin1")
		c.Set("user_role", "superadmin")
		c.Set("resource_owner", "uid-user1") // Different owner
		c.Next()
	})
	router.GET("/test", CheckOwnership(), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req := httptest.NewRequest("GET", "/test", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
}

// Test CheckOwnership without resource_owner (e.g., creation)
func TestCheckOwnership_NoResourceOwner(t *testing.T) {
	router := setupTestRouter()
	router.Use(func(c *gin.Context) {
		c.Set("user", "user1")
		c.Set("user_role", "user")
		// No resource_owner set
		c.Next()
	})
	router.GET("/test", CheckOwnership(), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req := httptest.NewRequest("GET", "/test", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
}

// Test CheckOwnership without user
func TestCheckOwnership_NoUser(t *testing.T) {
	router := setupTestRouter()
	router.Use(func(c *gin.Context) {
		// No user set
		c.Set("resource_owner", "user1")
		c.Next()
	})
	router.GET("/test", CheckOwnership(), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req := httptest.NewRequest("GET", "/test", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Contains(t, w.Body.String(), "user not authenticated")
}

// Test role hierarchy
func TestRequireRole_RoleHierarchy(t *testing.T) {
	tests := []struct {
		name         string
		userRole     string
		requiredRole string
		expectPass   bool
	}{
		// SuperAdmin tests
		{"superadmin accessing superadmin", "superadmin", "superadmin", true},
		{"superadmin accessing admin", "superadmin", "admin", true},
		{"superadmin accessing user", "superadmin", "user", true},

		// Admin tests
		{"admin accessing superadmin", "admin", "superadmin", false},
		{"admin accessing admin", "admin", "admin", true},
		{"admin accessing user", "admin", "user", true},

		// User tests
		{"user accessing superadmin", "user", "superadmin", false},
		{"user accessing admin", "user", "admin", false},
		{"user accessing user", "user", "user", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := setupTestRouter()

			router.Use(func(c *gin.Context) {
				c.Set("user_role", tt.userRole)
				c.Next()
			})

			middleware := &AuthMiddleware{}
			router.GET("/test", middleware.RequireRole(tt.requiredRole), func(c *gin.Context) {
				c.JSON(http.StatusOK, gin.H{"ok": true})
			})

			req := httptest.NewRequest("GET", "/test", nil)
			w := httptest.NewRecorder()

			router.ServeHTTP(w, req)

			if tt.expectPass {
				assert.Equal(t, http.StatusOK, w.Code, "Expected %s to access %s endpoint", tt.userRole, tt.requiredRole)
			} else {
				assert.Equal(t, http.StatusForbidden, w.Code, "Expected %s to be forbidden from %s endpoint", tt.userRole, tt.requiredRole)
			}
		})
	}
}
