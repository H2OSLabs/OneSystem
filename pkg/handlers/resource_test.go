package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/h2os/onesystem/pkg/db"
	"github.com/h2os/onesystem/pkg/eventbus"
	"github.com/h2os/onesystem/pkg/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// MockSecretManager implements the secret manager interface for testing
type MockSecretManager struct{}

func (m *MockSecretManager) ProcessSecretResource(resource map[string]interface{}) error {
	// Move stringData to data without encryption for testing
	if stringData, ok := resource["stringData"].(map[string]interface{}); ok {
		resource["data"] = stringData
		delete(resource, "stringData")
	}
	return nil
}

func (m *MockSecretManager) DecryptMap(data map[string]interface{}) (map[string]string, error) {
	// For testing, just convert to string map without decryption
	result := make(map[string]string)
	for k, v := range data {
		if str, ok := v.(string); ok {
			result[k] = str
		}
	}
	return result, nil
}

func setupTestDB(t *testing.T) *gorm.DB {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)

	// Run migrations
	// Run migrations manually for SQLite to avoid Postgres specific Index tags (USING gin)
	// err = db.AutoMigrate(&models.Resource{})
	err = db.Exec(`CREATE TABLE resources (
		id text primary key,
		api_version varchar(50) not null default 'v1',
		kind varchar(100) not null,
		metadata text not null,
		spec text not null,
		status text,
		data text,
		created_at datetime,
		updated_at datetime
	)`).Error
	require.NoError(t, err)

	// Create index on Kind (compatible with SQLite)
	err = db.Exec(`CREATE INDEX idx_kind ON resources(kind)`).Error
	require.NoError(t, err)

	// Namespace membership table for RBAC tests (no Postgres-specific indexes)
	err = db.AutoMigrate(&models.NamespaceMember{})
	require.NoError(t, err)

	return db
}

func setupTestHandler(t *testing.T) (*ResourceHandler, *gorm.DB) {
	testDB := setupTestDB(t)
	repo := db.NewResourceRepository(testDB)
	nsRepo := db.NewNamespaceRepository(testDB)
	secretManager := &MockSecretManager{}
	bus := eventbus.NewMemoryBus()
	handler := NewResourceHandler(repo, nsRepo, secretManager, bus)
	return handler, testDB
}

func setupTestRouter(handler *ResourceHandler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	return router
}

// Helper function to set user context
// user_id (OneAuth UUID) is the definitive identity for all comparisons.
// username is kept for display/logging only.
func setUserContext(c *gin.Context, username, role string) {
	c.Set("user", username)
	c.Set("user_id", "uid-"+username) // simulates OneAuth UUID
	c.Set("user_email", username+"@example.com")
	c.Set("user_role", role)
}

// Test P0 Security: CreateResource sets owner automatically
func TestCreateResource_SetOwner(t *testing.T) {
	handler, _ := setupTestHandler(t)
	router := setupTestRouter(handler)

	router.POST("/:resource", func(c *gin.Context) {
		// Simulate auth middleware setting user context
		setUserContext(c, "user1", "user")
		handler.CreateResource(c)
	})

	resource := map[string]interface{}{
		"apiVersion": "v1",
		"kind":       "Config",
		"metadata": map[string]interface{}{
			"name": "test-config",
		},
		"spec": map[string]interface{}{
			"key": "value",
		},
	}

	body, _ := json.Marshal(resource)
	req := httptest.NewRequest("POST", "/configs", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusCreated, w.Code)

	var result models.Resource
	err := json.Unmarshal(w.Body.Bytes(), &result)
	require.NoError(t, err)

	// Verify owner was set automatically to user_id (UUID)
	assert.Equal(t, "uid-user1", result.GetOwner())
}

// Test P0 Security: CreateResource requires authentication
func TestCreateResource_RequiresAuth(t *testing.T) {
	handler, _ := setupTestHandler(t)
	router := setupTestRouter(handler)

	router.POST("/:resource", handler.CreateResource)

	resource := map[string]interface{}{
		"apiVersion": "v1",
		"kind":       "Config",
		"metadata": map[string]interface{}{
			"name": "test-config",
		},
	}

	body, _ := json.Marshal(resource)
	req := httptest.NewRequest("POST", "/configs", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

// Test P0 Security: Namespace filtering for regular users
// NOTE: applyOwnerFilter now scopes by namespace (not owner) to support shared namespaces.
// Regular users default to their personal namespace ("user-<username>").
// Admins/superadmins see all namespaces (no filter applied).
func TestApplyOwnerFilter_User(t *testing.T) {
	handler, _ := setupTestHandler(t)

	tests := []struct {
		name              string
		userRole          string
		initialFilters    map[string]interface{}
		expectedNamespace string // "" means no namespace filter (admin sees all)
	}{
		{
			name:              "regular user - defaults to personal namespace",
			userRole:          "user",
			initialFilters:    map[string]interface{}{},
			expectedNamespace: "user-uid-user1",
		},
		{
			name:              "admin - no namespace filter",
			userRole:          "admin",
			initialFilters:    map[string]interface{}{},
			expectedNamespace: "",
		},
		{
			name:              "superadmin - no namespace filter",
			userRole:          "superadmin",
			initialFilters:    map[string]interface{}{},
			expectedNamespace: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create a test context
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			setUserContext(c, "user1", tt.userRole)

			filters := tt.initialFilters

			// Apply namespace-scoped owner filter
			handler.applyOwnerFilter(c, filters)

			if tt.expectedNamespace != "" {
				assert.Equal(t, tt.expectedNamespace, filters["namespace"])
			} else {
				_, hasNS := filters["namespace"]
				assert.False(t, hasNS)
			}
		})
	}
}

// Test P0 Security: ensureOwnerOrAdmin checks permissions
func TestEnsureOwnerOrAdmin(t *testing.T) {
	handler, _ := setupTestHandler(t)

	tests := []struct {
		name          string
		username      string
		userRole      string
		resourceOwner string
		expectAllowed bool
	}{
		{
			name:          "owner can access own resource",
			username:      "user1",
			userRole:      "user",
			resourceOwner: "uid-user1",
			expectAllowed: true,
		},
		{
			name:          "user cannot access others resource",
			username:      "user1",
			userRole:      "user",
			resourceOwner: "uid-user2",
			expectAllowed: false,
		},
		{
			name:          "admin can access any resource",
			username:      "admin1",
			userRole:      "admin",
			resourceOwner: "uid-user1",
			expectAllowed: true,
		},
		{
			name:          "superadmin can access any resource",
			username:      "superadmin1",
			userRole:      "superadmin",
			resourceOwner: "uid-user1",
			expectAllowed: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			setUserContext(c, tt.username, tt.userRole)

			resource := &models.Resource{
				Metadata: map[string]interface{}{
					"name":  "test-resource",
					"owner": tt.resourceOwner,
				},
			}

			result := handler.ensureOwnerOrAdmin(c, resource)

			assert.Equal(t, tt.expectAllowed, result)

			if !tt.expectAllowed {
				assert.Equal(t, http.StatusForbidden, w.Code)
			}
		})
	}
}

// Test P0 Security: canDecryptSecret permission check
func TestCanDecryptSecret(t *testing.T) {
	handler, _ := setupTestHandler(t)

	tests := []struct {
		name          string
		username      string
		userRole      string
		secretOwner   string
		expectAllowed bool
	}{
		{
			name:          "owner can decrypt own secret",
			username:      "user1",
			userRole:      "user",
			secretOwner:   "uid-user1",
			expectAllowed: true,
		},
		{
			name:          "user cannot decrypt others secret",
			username:      "user1",
			userRole:      "user",
			secretOwner:   "uid-user2",
			expectAllowed: false,
		},
		{
			name:          "admin cannot decrypt others secret",
			username:      "admin1",
			userRole:      "admin",
			secretOwner:   "uid-user1",
			expectAllowed: false,
		},
		{
			name:          "superadmin can decrypt any secret",
			username:      "superadmin1",
			userRole:      "superadmin",
			secretOwner:   "uid-user1",
			expectAllowed: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			setUserContext(c, tt.username, tt.userRole)

			resource := &models.Resource{
				Kind: "Secret",
				Metadata: map[string]interface{}{
					"name":  "test-secret",
					"owner": tt.secretOwner,
				},
			}

			result := handler.canDecryptSecret(c, resource)

			assert.Equal(t, tt.expectAllowed, result)
		})
	}
}

// Test P2 Enhancement: Fields filtering in GetResource
func TestGetResource_FieldsFiltering(t *testing.T) {
	handler, testDB := setupTestHandler(t)
	router := setupTestRouter(handler)

	// Create a test resource
	repo := db.NewResourceRepository(testDB)
	resource := &models.Resource{
		APIVersion: "v1",
		Kind:       "Config",
		Metadata: map[string]interface{}{
			"name":  "test-config",
			"owner": "uid-user1",
		},
		Spec: map[string]interface{}{
			"key1": "value1",
			"key2": "value2",
		},
		Status: map[string]interface{}{
			"phase": "Ready",
		},
	}
	err := repo.Create(resource)
	require.NoError(t, err)

	router.GET("/:resource/:name", func(c *gin.Context) {
		setUserContext(c, "user1", "user")
		handler.GetResource(c)
	})

	tests := []struct {
		name           string
		fields         string
		expectedFields []string
	}{
		{
			name:           "no fields - return all",
			fields:         "",
			expectedFields: []string{"apiVersion", "kind", "metadata", "spec", "status"},
		},
		{
			name:           "single field",
			fields:         "metadata",
			expectedFields: []string{"metadata"},
		},
		{
			name:           "multiple fields",
			fields:         "metadata,status",
			expectedFields: []string{"metadata", "status"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			url := "/configs/test-config"
			if tt.fields != "" {
				url += "?fields=" + tt.fields
			}

			req := httptest.NewRequest("GET", url, nil)
			w := httptest.NewRecorder()

			router.ServeHTTP(w, req)

			assert.Equal(t, http.StatusOK, w.Code)

			var result map[string]interface{}
			err := json.Unmarshal(w.Body.Bytes(), &result)
			require.NoError(t, err)

			// If no fields specified, should have all fields
			if tt.fields == "" {
				for _, field := range tt.expectedFields {
					assert.Contains(t, result, field)
				}
			} else {
				// Should only have requested fields
				for _, field := range tt.expectedFields {
					assert.Contains(t, result, field)
				}
				// Should not have other fields
				if len(tt.expectedFields) < 5 {
					assert.LessOrEqual(t, len(result), len(tt.expectedFields))
				}
			}
		})
	}
}

// Test P2 Enhancement: Fields filtering in ListResources
func TestListResources_FieldsFiltering(t *testing.T) {
	handler, testDB := setupTestHandler(t)
	router := setupTestRouter(handler)

	// Create test resources in the personal namespace so they pass the owner filter
	repo := db.NewResourceRepository(testDB)
	for i := 1; i <= 3; i++ {
		resource := &models.Resource{
			APIVersion: "v1",
			Kind:       "Config",
			Metadata: map[string]interface{}{
				"name":      "test-config-" + string(rune('0'+i)),
				"namespace": "user-uid-user1",
			},
			Spec: map[string]interface{}{
				"key": "value",
			},
		}
		err := repo.Create(resource)
		require.NoError(t, err)
	}

	router.GET("/:resource", func(c *gin.Context) {
		setUserContext(c, "user1", "user")
		handler.ListResources(c)
	})

	req := httptest.NewRequest("GET", "/configs?fields=metadata", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var result map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &result)
	require.NoError(t, err)

	items, ok := result["items"].([]interface{})
	require.True(t, ok)
	assert.Greater(t, len(items), 0)

	// Check first item has only metadata field
	if len(items) > 0 {
		firstItem, ok := items[0].(map[string]interface{})
		require.True(t, ok)
		assert.Contains(t, firstItem, "metadata")
		// Should have fewer fields than full resource
		assert.LessOrEqual(t, len(firstItem), 2) // metadata + maybe one more
	}
}

// Test filterFields helper function
func TestFilterFields(t *testing.T) {
	resource := &models.Resource{
		APIVersion: "v1",
		Kind:       "Config",
		Metadata: map[string]interface{}{
			"name": "test",
		},
		Spec: map[string]interface{}{
			"key": "value",
		},
	}

	tests := []struct {
		name           string
		fields         []string
		expectedFields []string
	}{
		{
			name:           "no fields - return all",
			fields:         []string{},
			expectedFields: []string{"apiVersion", "kind", "metadata", "spec"},
		},
		{
			name:           "single field",
			fields:         []string{"metadata"},
			expectedFields: []string{"metadata"},
		},
		{
			name:           "multiple fields",
			fields:         []string{"kind", "metadata"},
			expectedFields: []string{"kind", "metadata"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := filterFields(resource, tt.fields)

			if len(tt.fields) == 0 {
				// Should have all fields
				for _, field := range tt.expectedFields {
					assert.Contains(t, result, field)
				}
			} else {
				// Should only have requested fields
				for _, field := range tt.expectedFields {
					assert.Contains(t, result, field)
				}
				assert.Equal(t, len(tt.expectedFields), len(result))
			}
		})
	}
}

// Test UpdateResource with owner check
func TestUpdateResource_OwnerCheck(t *testing.T) {
	handler, testDB := setupTestHandler(t)

	// Create a test resource owned by user1
	repo := db.NewResourceRepository(testDB)
	resource := &models.Resource{
		APIVersion: "v1",
		Kind:       "Config",
		Metadata: map[string]interface{}{
			"name":  "test-config",
			"owner": "uid-user1",
		},
		Spec: map[string]interface{}{
			"key": "value",
		},
	}
	err := repo.Create(resource)
	require.NoError(t, err)

	tests := []struct {
		name           string
		username       string
		userRole       string
		expectedStatus int
	}{
		{
			name:           "owner can update",
			username:       "user1",
			userRole:       "user",
			expectedStatus: http.StatusOK,
		},
		{
			name:           "other user cannot update",
			username:       "user2",
			userRole:       "user",
			expectedStatus: http.StatusForbidden,
		},
		{
			name:           "admin can update",
			username:       "admin1",
			userRole:       "admin",
			expectedStatus: http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := setupTestRouter(handler)
			router.PUT("/:resource/:name", func(c *gin.Context) {
				setUserContext(c, tt.username, tt.userRole)
				handler.UpdateResource(c)
			})

			updateData := map[string]interface{}{
				"apiVersion": "v1",
				"kind":       "Config",
				"metadata": map[string]interface{}{
					"name": "test-config",
				},
				"spec": map[string]interface{}{
					"key": "updated-value",
				},
			}

			body, _ := json.Marshal(updateData)
			req := httptest.NewRequest("PUT", "/configs/test-config", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()

			router.ServeHTTP(w, req)

			assert.Equal(t, tt.expectedStatus, w.Code)
		})
	}
}

// Test DeleteResource with owner check
func TestDeleteResource_OwnerCheck(t *testing.T) {
	tests := []struct {
		name           string
		username       string
		userRole       string
		expectedStatus int
	}{
		{
			name:           "owner can delete",
			username:       "user1",
			userRole:       "user",
			expectedStatus: http.StatusNoContent,
		},
		{
			name:           "other user cannot delete",
			username:       "user2",
			userRole:       "user",
			expectedStatus: http.StatusForbidden,
		},
		{
			name:           "admin can delete",
			username:       "admin1",
			userRole:       "admin",
			expectedStatus: http.StatusNoContent,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler, testDB := setupTestHandler(t)
			router := setupTestRouter(handler)

			// Create a test resource for each test
			repo := db.NewResourceRepository(testDB)
			resource := &models.Resource{
				APIVersion: "v1",
				Kind:       "Config",
				Metadata: map[string]interface{}{
					"name":  "test-config-delete",
					"owner": "uid-user1",
				},
			}
			err := repo.Create(resource)
			require.NoError(t, err)

			router.DELETE("/:resource/:name", func(c *gin.Context) {
				setUserContext(c, tt.username, tt.userRole)
				handler.DeleteResource(c)
			})

			req := httptest.NewRequest("DELETE", "/configs/test-config-delete", nil)
			w := httptest.NewRecorder()

			router.ServeHTTP(w, req)

			assert.Equal(t, tt.expectedStatus, w.Code)
		})
	}
}

// Test HealthCheck
func TestHealthCheck(t *testing.T) {
	handler, _ := setupTestHandler(t)
	router := setupTestRouter(handler)

	router.GET("/health", handler.HealthCheck)

	req := httptest.NewRequest("GET", "/health", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var result map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &result)
	require.NoError(t, err)

	assert.Equal(t, "healthy", result["status"])
	assert.Equal(t, "v1.0.0", result["version"])
}

// Test Event Bus Integration
func TestCreateResource_PublishesEvent(t *testing.T) {
	testDB := setupTestDB(t)
	repo := db.NewResourceRepository(testDB)
	nsRepo := db.NewNamespaceRepository(testDB)
	secretManager := &MockSecretManager{}
	bus := eventbus.NewMemoryBus()
	handler := NewResourceHandler(repo, nsRepo, secretManager, bus)
	router := setupTestRouter(handler)

	// Subscribe to event
	eventCh := make(chan interface{}, 1)
	err := bus.Subscribe("resource.created", func(_ context.Context, event interface{}) error {
		eventCh <- event
		return nil
	})
	require.NoError(t, err)

	router.POST("/:resource", func(c *gin.Context) {
		setUserContext(c, "user1", "user")
		handler.CreateResource(c)
	})

	metadata := map[string]interface{}{
		"name": "event-test-resource",
	}
	spec := map[string]interface{}{
		"field": "value",
	}
	body, _ := json.Marshal(map[string]interface{}{
		"kind":       "Config",
		"apiVersion": "v1",
		"metadata":   metadata,
		"spec":       spec,
	})

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "/configs", bytes.NewBuffer(body))
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusCreated, w.Code)

	// Verify event received
	select {
	case event := <-eventCh:
		resource, ok := event.(*models.Resource)
		require.True(t, ok, "event should be *models.Resource")
		assert.Equal(t, "event-test-resource", resource.Metadata["name"])
	case <-time.After(1 * time.Second):
		t.Fatal("timeout waiting for event")
	}
}

// ─── Namespace RBAC: CreateResource ──────────────────────────────────────────

// TestCreateResource_ViewerBlockedFromSharedNamespace verifies that a namespace viewer
// (read-only) cannot create resources in a shared namespace.
func TestCreateResource_ViewerBlockedFromSharedNamespace(t *testing.T) {
	handler, testDB := setupTestHandler(t)
	router := setupTestRouter(handler)

	// Seed: user1 is only viewer in team-ns → cannot write
	testDB.Create(&models.NamespaceMember{
		Namespace: "team-ns",
		UserID:    "uid-user1",
		Role:      models.NamespaceRoleViewer,
	})

	router.POST("/:resource", func(c *gin.Context) {
		setUserContext(c, "user1", "user")
		handler.CreateResource(c)
	})

	body, _ := json.Marshal(map[string]interface{}{
		"apiVersion": "v1",
		"kind":       "Config",
		"metadata":   map[string]interface{}{"name": "blocked-cfg", "namespace": "team-ns"},
		"spec":       map[string]interface{}{"k": "v"},
	})
	req := httptest.NewRequest("POST", "/configs", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusForbidden, w.Code)
}

// TestCreateResource_EditorAllowedInSharedNamespace verifies that a namespace editor
// can create resources in the shared namespace.
func TestCreateResource_EditorAllowedInSharedNamespace(t *testing.T) {
	handler, testDB := setupTestHandler(t)
	router := setupTestRouter(handler)

	testDB.Create(&models.NamespaceMember{
		Namespace: "team-dev",
		UserID:    "uid-user1",
		Role:      models.NamespaceRoleEditor,
	})

	router.POST("/:resource", func(c *gin.Context) {
		setUserContext(c, "user1", "user")
		handler.CreateResource(c)
	})

	body, _ := json.Marshal(map[string]interface{}{
		"apiVersion": "v1",
		"kind":       "Config",
		"metadata":   map[string]interface{}{"name": "allowed-cfg", "namespace": "team-dev"},
		"spec":       map[string]interface{}{"env": "staging"},
	})
	req := httptest.NewRequest("POST", "/configs", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusCreated, w.Code)
}

// ─── Namespace RBAC: ensureOwnerOrAdmin with membership ──────────────────────

// TestEnsureOwnerOrAdmin_NamespaceMemberHasReadAccess verifies that a user who is
// a member (viewer) of a shared namespace can read resources owned by others in that namespace.
func TestEnsureOwnerOrAdmin_NamespaceMemberHasReadAccess(t *testing.T) {
	handler, testDB := setupTestHandler(t)

	testDB.Create(&models.NamespaceMember{
		Namespace: "team-shared",
		UserID:    "uid-user2",
		Role:      models.NamespaceRoleViewer,
	})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	setUserContext(c, "user2", "user")

	resource := &models.Resource{
		Metadata: map[string]interface{}{
			"name":      "shared-resource",
			"owner":     "uid-user1",
			"namespace": "team-shared",
		},
	}

	result := handler.ensureOwnerOrAdmin(c, resource)
	assert.True(t, result, "namespace viewer should have read access to shared resources")
}

// TestEnsureOwnerOrAdmin_NonMemberBlocked verifies that a non-member user cannot
// access resources in a namespace they don't belong to.
func TestEnsureOwnerOrAdmin_NonMemberBlocked(t *testing.T) {
	handler, _ := setupTestHandler(t)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	setUserContext(c, "stranger", "user")

	resource := &models.Resource{
		Metadata: map[string]interface{}{
			"name":      "private-resource",
			"owner":     "uid-user1",
			"namespace": "team-classified",
		},
	}

	result := handler.ensureOwnerOrAdmin(c, resource)
	assert.False(t, result)
	assert.Equal(t, http.StatusForbidden, w.Code)
}

// ─── Namespace RBAC: canDecryptSecret with namespace membership ───────────────

// TestCanDecryptSecret_NamespaceEditorCanDecrypt verifies that a namespace editor
// (write permission) can decrypt shared Secrets.
func TestCanDecryptSecret_NamespaceEditorCanDecrypt(t *testing.T) {
	handler, testDB := setupTestHandler(t)

	testDB.Create(&models.NamespaceMember{
		Namespace: "team-shared",
		UserID:    "uid-user2",
		Role:      models.NamespaceRoleEditor,
	})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	setUserContext(c, "user2", "user")

	resource := &models.Resource{
		Kind: "Secret",
		Metadata: map[string]interface{}{
			"name":      "shared-secret",
			"owner":     "uid-user1",
			"namespace": "team-shared",
		},
	}

	assert.True(t, handler.canDecryptSecret(c, resource))
}

// TestCanDecryptSecret_NamespaceViewerCannotDecrypt verifies that a viewer (read-only)
// cannot decrypt Secrets even in a namespace they belong to.
func TestCanDecryptSecret_NamespaceViewerCannotDecrypt(t *testing.T) {
	handler, testDB := setupTestHandler(t)

	testDB.Create(&models.NamespaceMember{
		Namespace: "team-shared",
		UserID:    "uid-user3",
		Role:      models.NamespaceRoleViewer,
	})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	setUserContext(c, "user3", "user")

	resource := &models.Resource{
		Kind: "Secret",
		Metadata: map[string]interface{}{
			"name":      "shared-secret",
			"owner":     "uid-user1",
			"namespace": "team-shared",
		},
	}

	assert.False(t, handler.canDecryptSecret(c, resource))
}

// ─── MoveResource ─────────────────────────────────────────────────────────────

// TestMoveResource_OwnerMovesToSharedNamespaceWithEditorRole tests the happy path:
// resource owner with editor membership in the target namespace can move the resource.
func TestMoveResource_OwnerMovesToSharedNamespaceWithEditorRole(t *testing.T) {
	handler, testDB := setupTestHandler(t)
	router := setupTestRouter(handler)

	// Seed the resource owned by user1
	repo := db.NewResourceRepository(testDB)
	resource := &models.Resource{
		Kind: "Machine",
		Metadata: map[string]interface{}{
			"name":      "gpu-node-1",
			"owner":     "uid-user1",
			"namespace": "user-uid-user1",
		},
		Spec: map[string]interface{}{"cpu": 4},
	}
	require.NoError(t, repo.Create(resource))

	// Seed: user1 is editor in team-ml
	testDB.Create(&models.NamespaceMember{Namespace: "team-ml", UserID: "uid-user1", Role: models.NamespaceRoleEditor})

	router.POST("/:resource/:name/move", func(c *gin.Context) {
		setUserContext(c, "user1", "user")
		handler.MoveResource(c)
	})

	body, _ := json.Marshal(map[string]string{
		"to_namespace":   "team-ml",
		"from_namespace": "user-uid-user1",
	})
	req := httptest.NewRequest("POST", "/machines/gpu-node-1/move", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	var result map[string]interface{}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
	assert.Equal(t, "team-ml", result["to_namespace"])
	assert.Equal(t, "user-uid-user1", result["from_namespace"])
}

// TestMoveResource_SameNamespaceRejected verifies that moving a resource to its
// current namespace returns 400.
func TestMoveResource_SameNamespaceRejected(t *testing.T) {
	handler, testDB := setupTestHandler(t)
	router := setupTestRouter(handler)

	repo := db.NewResourceRepository(testDB)
	resource := &models.Resource{
		Kind: "Machine",
		Metadata: map[string]interface{}{
			"name":      "my-server",
			"owner":     "uid-user1",
			"namespace": "team-a",
		},
		Spec: map[string]interface{}{},
	}
	require.NoError(t, repo.Create(resource))
	testDB.Create(&models.NamespaceMember{Namespace: "team-a", UserID: "uid-user1", Role: models.NamespaceRoleEditor})

	router.POST("/:resource/:name/move", func(c *gin.Context) {
		setUserContext(c, "user1", "user")
		handler.MoveResource(c)
	})

	body, _ := json.Marshal(map[string]string{
		"to_namespace":   "team-a",
		"from_namespace": "team-a",
	})
	req := httptest.NewRequest("POST", "/machines/my-server/move", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

// TestMoveResource_ForbiddenWithoutTargetNamespaceMembership verifies that a user
// without editor/admin role in the target namespace is rejected with 403.
func TestMoveResource_ForbiddenWithoutTargetNamespaceMembership(t *testing.T) {
	handler, testDB := setupTestHandler(t)
	router := setupTestRouter(handler)

	repo := db.NewResourceRepository(testDB)
	resource := &models.Resource{
		Kind: "Machine",
		Metadata: map[string]interface{}{
			"name":      "my-server",
			"owner":     "uid-user1",
			"namespace": "user-uid-user1",
		},
		Spec: map[string]interface{}{},
	}
	require.NoError(t, repo.Create(resource))
	// NOTE: user1 has NO membership in "team-locked"

	router.POST("/:resource/:name/move", func(c *gin.Context) {
		setUserContext(c, "user1", "user")
		handler.MoveResource(c)
	})

	body, _ := json.Marshal(map[string]string{
		"to_namespace":   "team-locked",
		"from_namespace": "user-uid-user1", // required to locate the resource
	})
	req := httptest.NewRequest("POST", "/machines/my-server/move", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusForbidden, w.Code)
}

// TestMoveResource_AdminCanMoveAnyResource verifies that a global admin bypasses
// all namespace membership checks and can move any resource to any namespace.
func TestMoveResource_AdminCanMoveAnyResource(t *testing.T) {
	handler, testDB := setupTestHandler(t)
	router := setupTestRouter(handler)

	repo := db.NewResourceRepository(testDB)
	resource := &models.Resource{
		Kind: "Machine",
		Metadata: map[string]interface{}{
			"name":      "any-server",
			"owner":     "uid-user1",
			"namespace": "user-uid-user1",
		},
		Spec: map[string]interface{}{},
	}
	require.NoError(t, repo.Create(resource))

	router.POST("/:resource/:name/move", func(c *gin.Context) {
		setUserContext(c, "admin1", "admin")
		handler.MoveResource(c)
	})

	body, _ := json.Marshal(map[string]string{
		"to_namespace":   "any-namespace",
		"from_namespace": "user-uid-user1", // required to locate the resource
	})
	req := httptest.NewRequest("POST", "/machines/any-server/move", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
}

// TestMoveResource_OwnerMovesToPersonalNamespace verifies that moving to a personal
// namespace ("user-<username>") does not require namespace membership.
func TestMoveResource_OwnerMovesToPersonalNamespace(t *testing.T) {
	handler, testDB := setupTestHandler(t)
	router := setupTestRouter(handler)

	// Resource is in team-a (user1 is editor there so ensureOwnerOrAdmin passes via ownership)
	repo := db.NewResourceRepository(testDB)
	resource := &models.Resource{
		Kind: "Config",
		Metadata: map[string]interface{}{
			"name":      "my-cfg",
			"owner":     "uid-user1",
			"namespace": "team-a",
		},
		Spec: map[string]interface{}{},
	}
	require.NoError(t, repo.Create(resource))

	router.POST("/:resource/:name/move", func(c *gin.Context) {
		setUserContext(c, "user1", "user")
		handler.MoveResource(c)
	})

	// Move to own personal namespace — no nsRepo check required
	body, _ := json.Marshal(map[string]string{
		"to_namespace":   "user-uid-user1",
		"from_namespace": "team-a",
	})
	req := httptest.NewRequest("POST", "/configs/my-cfg/move", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
}

// TestMoveResource_NotFound verifies that moving a non-existent resource returns 404.
func TestMoveResource_NotFound(t *testing.T) {
	handler, _ := setupTestHandler(t)
	router := setupTestRouter(handler)

	router.POST("/:resource/:name/move", func(c *gin.Context) {
		setUserContext(c, "user1", "user")
		handler.MoveResource(c)
	})

	body, _ := json.Marshal(map[string]string{"to_namespace": "team-ml"})
	req := httptest.NewRequest("POST", "/machines/ghost-node/move", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusNotFound, w.Code)
}
