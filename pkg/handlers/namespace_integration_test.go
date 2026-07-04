package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/h2os/onesystem/pkg/db"
	"github.com/h2os/onesystem/pkg/eventbus"
	"github.com/h2os/onesystem/pkg/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// ─── Integration test setup ────────────────────────────────────────────────

func integrationDB(t *testing.T) *gorm.DB {
	t.Helper()
	host := osEnvOrDefault("DB_HOST", "localhost")
	user := osEnvOrDefault("DB_USER", "onesystem")
	password := osEnvOrDefault("DB_PASSWORD", "onesystem")
	dbname := osEnvOrDefault("DB_NAME_TEST", "onesystem_test")

	cfg := db.Config{
		Host:     host,
		Port:     5432,
		User:     user,
		Password: password,
		DBName:   dbname,
		SSLMode:  "disable",
	}
	if err := db.InitDB(cfg); err != nil {
		t.Skipf("Skipping namespace handler integration test (DB unavailable: %v)", err)
	}
	if err := db.AutoMigrate(); err != nil {
		t.Fatalf("AutoMigrate failed: %v", err)
	}
	return db.DB
}

func osEnvOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// setNsUserContext injects auth context into gin for namespace handler tests.
// user_id (OneAuth UUID) is the definitive identity for all comparisons.
func setNsUserContext(c *gin.Context, user, role string) {
	c.Set("user", user)
	c.Set("user_id", "uid-"+user) // simulates OneAuth UUID
	c.Set("user_role", role)
}

func buildNsRouter(handler *NamespaceHandler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	ns := r.Group("/api/v1/namespaces")
	ns.POST("", func(c *gin.Context) {
		setNsUserContext(c, "alice", "user")
		handler.CreateNamespace(c)
	})
	ns.GET("", func(c *gin.Context) {
		setNsUserContext(c, "alice", "user")
		handler.ListNamespaces(c)
	})
	ns.GET("/:name", func(c *gin.Context) {
		setNsUserContext(c, "alice", "user")
		handler.GetNamespace(c)
	})
	ns.POST("/:name/members", func(c *gin.Context) {
		setNsUserContext(c, "alice", "user")
		handler.AddMember(c)
	})
	ns.DELETE("/:name/members/:userId", func(c *gin.Context) {
		setNsUserContext(c, "alice", "user")
		handler.RemoveMember(c)
	})
	ns.DELETE("/:name", func(c *gin.Context) {
		setNsUserContext(c, "alice", "user")
		handler.DeleteNamespace(c)
	})
	return r
}

func buildNsRouterAs(handler *NamespaceHandler, user, role string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	ns := r.Group("/api/v1/namespaces")
	ns.POST("", func(c *gin.Context) { setNsUserContext(c, user, role); handler.CreateNamespace(c) })
	ns.GET("", func(c *gin.Context) { setNsUserContext(c, user, role); handler.ListNamespaces(c) })
	ns.GET("/:name", func(c *gin.Context) { setNsUserContext(c, user, role); handler.GetNamespace(c) })
	ns.POST("/:name/members", func(c *gin.Context) { setNsUserContext(c, user, role); handler.AddMember(c) })
	ns.DELETE("/:name/members/:userId", func(c *gin.Context) { setNsUserContext(c, user, role); handler.RemoveMember(c) })
	ns.DELETE("/:name", func(c *gin.Context) { setNsUserContext(c, user, role); handler.DeleteNamespace(c) })
	return r
}

// uniqueNs generates a test-unique namespace name.
func uniqueNs(prefix string) string {
	return fmt.Sprintf("test-%s-%d", prefix, uniqueCounter())
}

var counter int

func uniqueCounter() int { counter++; return counter }

// cleanupNs removes namespace and member rows created by tests.
func cleanupNs(t *testing.T, gdb *gorm.DB, names ...string) {
	t.Helper()
	for _, n := range names {
		gdb.Where("namespace = ?", n).Delete(&models.NamespaceMember{})
		gdb.Where("name = ?", n).Delete(&models.Namespace{})
	}
}

// ─── Tests ─────────────────────────────────────────────────────────────────

func TestNsHandler_CreateNamespace_Postgres(t *testing.T) {
	gdb := integrationDB(t)
	bus := eventbus.NewMemoryBus()
	defer bus.Close()
	handler := NewNamespaceHandler(gdb, bus, db.NewResourceRepository(gdb))
	router := buildNsRouter(handler)

	nsName := uniqueNs("create")
	defer cleanupNs(t, gdb, nsName)

	body, _ := json.Marshal(map[string]string{"name": nsName})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/namespaces", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusCreated, w.Code)
	var resp models.Namespace
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, nsName, resp.Name)
	assert.Equal(t, "uid-alice", resp.Owner)

	// Owner should automatically be added as admin
	var member models.NamespaceMember
	err := gdb.Where("namespace = ? AND user_id = ?", nsName, "uid-alice").First(&member).Error
	require.NoError(t, err)
	assert.Equal(t, models.NamespaceRoleAdmin, member.Role)
}

func TestNsHandler_CreateNamespace_Duplicate_Conflict(t *testing.T) {
	gdb := integrationDB(t)
	bus := eventbus.NewMemoryBus()
	defer bus.Close()
	handler := NewNamespaceHandler(gdb, bus, db.NewResourceRepository(gdb))
	router := buildNsRouter(handler)

	nsName := uniqueNs("dup")
	defer cleanupNs(t, gdb, nsName)

	body, _ := json.Marshal(map[string]string{"name": nsName})

	// First creation → 201
	req := httptest.NewRequest(http.MethodPost, "/api/v1/namespaces", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code)

	// Second creation → 409
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/namespaces", bytes.NewReader(body))
	req2.Header.Set("Content-Type", "application/json")
	w2 := httptest.NewRecorder()
	router.ServeHTTP(w2, req2)
	assert.Equal(t, http.StatusConflict, w2.Code)
}

func TestNsHandler_CreateNamespace_RequiresAuth(t *testing.T) {
	gdb := integrationDB(t)
	bus := eventbus.NewMemoryBus()
	defer bus.Close()
	handler := NewNamespaceHandler(gdb, bus, db.NewResourceRepository(gdb))

	// Router with empty user
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/api/v1/namespaces", func(c *gin.Context) {
		// no user set
		handler.CreateNamespace(c)
	})

	body, _ := json.Marshal(map[string]string{"name": "should-fail"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/namespaces", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestNsHandler_ListNamespaces_UserSeesOwn(t *testing.T) {
	gdb := integrationDB(t)
	bus := eventbus.NewMemoryBus()
	defer bus.Close()
	handler := NewNamespaceHandler(gdb, bus, db.NewResourceRepository(gdb))
	router := buildNsRouter(handler)

	ns1 := uniqueNs("list-a")
	ns2 := uniqueNs("list-b")
	defer cleanupNs(t, gdb, ns1, ns2)

	for _, n := range []string{ns1, ns2} {
		body, _ := json.Marshal(map[string]string{"name": n})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/namespaces", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, http.StatusCreated, w.Code)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/namespaces", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	var result struct {
		Items []models.Namespace `json:"items"`
		Total int                `json:"total"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
	assert.GreaterOrEqual(t, result.Total, 2)
	// Verify both namespaces appear
	names := make(map[string]bool)
	for _, n := range result.Items {
		names[n.Name] = true
	}
	assert.True(t, names[ns1], "ns1 should appear in list")
	assert.True(t, names[ns2], "ns2 should appear in list")
}

func TestNsHandler_ListNamespaces_AdminSeesAll(t *testing.T) {
	gdb := integrationDB(t)
	bus := eventbus.NewMemoryBus()
	defer bus.Close()
	handler := NewNamespaceHandler(gdb, bus, db.NewResourceRepository(gdb))
	adminRouter := buildNsRouterAs(handler, "superadmin", "superadmin")
	aliceRouter := buildNsRouter(handler)

	nsName := uniqueNs("admin-see")
	defer cleanupNs(t, gdb, nsName)

	// Alice creates a namespace
	body, _ := json.Marshal(map[string]string{"name": nsName})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/namespaces", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	aliceRouter.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code)

	// Admin lists namespaces — should see alice's namespace
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/namespaces", nil)
	w2 := httptest.NewRecorder()
	adminRouter.ServeHTTP(w2, req2)
	assert.Equal(t, http.StatusOK, w2.Code)
	var result struct {
		Items []models.Namespace `json:"items"`
	}
	require.NoError(t, json.Unmarshal(w2.Body.Bytes(), &result))
	found := false
	for _, n := range result.Items {
		if n.Name == nsName {
			found = true
		}
	}
	assert.True(t, found, "admin should see alice's namespace")
}

func TestNsHandler_GetNamespace_Found(t *testing.T) {
	gdb := integrationDB(t)
	bus := eventbus.NewMemoryBus()
	defer bus.Close()
	handler := NewNamespaceHandler(gdb, bus, db.NewResourceRepository(gdb))
	router := buildNsRouter(handler)

	nsName := uniqueNs("get")
	defer cleanupNs(t, gdb, nsName)

	// Create
	body, _ := json.Marshal(map[string]string{"name": nsName})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/namespaces", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(httptest.NewRecorder(), req)

	// Get
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/namespaces/"+nsName, nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req2)

	assert.Equal(t, http.StatusOK, w.Code)
	var resp models.Namespace
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, nsName, resp.Name)
	assert.Equal(t, "uid-alice", resp.Owner)
}

func TestNsHandler_GetNamespace_NotFound(t *testing.T) {
	gdb := integrationDB(t)
	bus := eventbus.NewMemoryBus()
	defer bus.Close()
	handler := NewNamespaceHandler(gdb, bus, db.NewResourceRepository(gdb))
	router := buildNsRouter(handler)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/namespaces/does-not-exist-xyz", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestNsHandler_AddMember_Success(t *testing.T) {
	gdb := integrationDB(t)
	bus := eventbus.NewMemoryBus()
	defer bus.Close()
	handler := NewNamespaceHandler(gdb, bus, db.NewResourceRepository(gdb))
	router := buildNsRouter(handler)

	nsName := uniqueNs("addm")
	defer cleanupNs(t, gdb, nsName)

	// Create namespace as alice
	body, _ := json.Marshal(map[string]string{"name": nsName})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/namespaces", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(httptest.NewRecorder(), req)

	// Add bob as editor
	addBody, _ := json.Marshal(map[string]string{"user_id": "bob", "role": "editor"})
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/namespaces/"+nsName+"/members", bytes.NewReader(addBody))
	req2.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req2)

	assert.Equal(t, http.StatusOK, w.Code)
	var member models.NamespaceMember
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &member))
	assert.Equal(t, "bob", member.UserID)
	assert.Equal(t, "editor", member.Role)

	// Verify member persisted in DB
	var dbMember models.NamespaceMember
	err := gdb.Where("namespace = ? AND user_id = ?", nsName, "bob").First(&dbMember).Error
	require.NoError(t, err)
	assert.Equal(t, "editor", dbMember.Role)
}

func TestNsHandler_AddMember_InvalidRole(t *testing.T) {
	gdb := integrationDB(t)
	bus := eventbus.NewMemoryBus()
	defer bus.Close()
	handler := NewNamespaceHandler(gdb, bus, db.NewResourceRepository(gdb))
	router := buildNsRouter(handler)

	nsName := uniqueNs("badrol")
	defer cleanupNs(t, gdb, nsName)

	body, _ := json.Marshal(map[string]string{"name": nsName})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/namespaces", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(httptest.NewRecorder(), req)

	addBody, _ := json.Marshal(map[string]string{"user_id": "bob", "role": "superking"})
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/namespaces/"+nsName+"/members", bytes.NewReader(addBody))
	req2.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req2)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestNsHandler_AddMember_NonAdminForbidden(t *testing.T) {
	gdb := integrationDB(t)
	bus := eventbus.NewMemoryBus()
	defer bus.Close()
	handler := NewNamespaceHandler(gdb, bus, db.NewResourceRepository(gdb))
	aliceRouter := buildNsRouterAs(handler, "alice", "user")
	bobRouter := buildNsRouterAs(handler, "bob", "user")

	nsName := uniqueNs("nonadm")
	defer cleanupNs(t, gdb, nsName)

	// Alice creates namespace
	body, _ := json.Marshal(map[string]string{"name": nsName})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/namespaces", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	aliceRouter.ServeHTTP(httptest.NewRecorder(), req)

	// Bob (not admin) tries to add charlie → 403
	addBody, _ := json.Marshal(map[string]string{"user_id": "charlie", "role": "viewer"})
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/namespaces/"+nsName+"/members", bytes.NewReader(addBody))
	req2.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	bobRouter.ServeHTTP(w, req2)
	assert.Equal(t, http.StatusForbidden, w.Code)
}

func TestNsHandler_RemoveMember_Success(t *testing.T) {
	gdb := integrationDB(t)
	bus := eventbus.NewMemoryBus()
	defer bus.Close()
	handler := NewNamespaceHandler(gdb, bus, db.NewResourceRepository(gdb))
	router := buildNsRouter(handler)

	nsName := uniqueNs("rmm")
	defer cleanupNs(t, gdb, nsName)

	// Create namespace and add bob
	body, _ := json.Marshal(map[string]string{"name": nsName})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/namespaces", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(httptest.NewRecorder(), req)

	addBody, _ := json.Marshal(map[string]string{"user_id": "bob", "role": "viewer"})
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/namespaces/"+nsName+"/members", bytes.NewReader(addBody))
	req2.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(httptest.NewRecorder(), req2)

	// Remove bob
	req3 := httptest.NewRequest(http.MethodDelete, "/api/v1/namespaces/"+nsName+"/members/bob", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req3)
	assert.Equal(t, http.StatusNoContent, w.Code)

	// Verify bob is gone
	var count int64
	gdb.Model(&models.NamespaceMember{}).Where("namespace = ? AND user_id = ?", nsName, "bob").Count(&count)
	assert.Equal(t, int64(0), count)
}

func TestNsHandler_RemoveMember_CannotRemoveOwner(t *testing.T) {
	gdb := integrationDB(t)
	bus := eventbus.NewMemoryBus()
	defer bus.Close()
	handler := NewNamespaceHandler(gdb, bus, db.NewResourceRepository(gdb))
	router := buildNsRouter(handler)

	nsName := uniqueNs("rmown")
	defer cleanupNs(t, gdb, nsName)

	body, _ := json.Marshal(map[string]string{"name": nsName})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/namespaces", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(httptest.NewRecorder(), req)

	// Try to remove alice (owner) — should get 400
	req2 := httptest.NewRequest(http.MethodDelete, "/api/v1/namespaces/"+nsName+"/members/uid-alice", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req2)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestNsHandler_RemoveMember_NotFound(t *testing.T) {
	gdb := integrationDB(t)
	bus := eventbus.NewMemoryBus()
	defer bus.Close()
	handler := NewNamespaceHandler(gdb, bus, db.NewResourceRepository(gdb))
	router := buildNsRouter(handler)

	nsName := uniqueNs("rmnf")
	defer cleanupNs(t, gdb, nsName)

	body, _ := json.Marshal(map[string]string{"name": nsName})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/namespaces", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(httptest.NewRecorder(), req)

	req2 := httptest.NewRequest(http.MethodDelete, "/api/v1/namespaces/"+nsName+"/members/nobody", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req2)
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestNsHandler_DeleteNamespace_Success(t *testing.T) {
	gdb := integrationDB(t)
	bus := eventbus.NewMemoryBus()
	defer bus.Close()
	handler := NewNamespaceHandler(gdb, bus, db.NewResourceRepository(gdb))
	router := buildNsRouter(handler)

	nsName := uniqueNs("del")
	// no defer cleanupNs — the delete should clean it up

	body, _ := json.Marshal(map[string]string{"name": nsName})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/namespaces", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(httptest.NewRecorder(), req)

	req2 := httptest.NewRequest(http.MethodDelete, "/api/v1/namespaces/"+nsName, nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req2)
	assert.Equal(t, http.StatusNoContent, w.Code)

	// Verify namespace is gone
	var count int64
	gdb.Model(&models.Namespace{}).Where("name = ?", nsName).Count(&count)
	assert.Equal(t, int64(0), count)
}

func TestNsHandler_DeleteNamespace_NonOwnerForbidden(t *testing.T) {
	gdb := integrationDB(t)
	bus := eventbus.NewMemoryBus()
	defer bus.Close()
	handler := NewNamespaceHandler(gdb, bus, db.NewResourceRepository(gdb))
	aliceRouter := buildNsRouterAs(handler, "alice", "user")
	bobRouter := buildNsRouterAs(handler, "bob", "user")

	nsName := uniqueNs("delown")
	defer cleanupNs(t, gdb, nsName)

	body, _ := json.Marshal(map[string]string{"name": nsName})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/namespaces", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	aliceRouter.ServeHTTP(httptest.NewRecorder(), req)

	// Bob tries to delete alice's namespace → 403
	req2 := httptest.NewRequest(http.MethodDelete, "/api/v1/namespaces/"+nsName, nil)
	w := httptest.NewRecorder()
	bobRouter.ServeHTTP(w, req2)
	assert.Equal(t, http.StatusForbidden, w.Code)
}

func TestNsHandler_DeleteNamespace_NotFound(t *testing.T) {
	gdb := integrationDB(t)
	bus := eventbus.NewMemoryBus()
	defer bus.Close()
	handler := NewNamespaceHandler(gdb, bus, db.NewResourceRepository(gdb))
	router := buildNsRouter(handler)

	req := httptest.NewRequest(http.MethodDelete, "/api/v1/namespaces/nonexistent-xyz-abc", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestNsHandler_AddMember_UpsertRole(t *testing.T) {
	gdb := integrationDB(t)
	bus := eventbus.NewMemoryBus()
	defer bus.Close()
	handler := NewNamespaceHandler(gdb, bus, db.NewResourceRepository(gdb))
	router := buildNsRouter(handler)

	nsName := uniqueNs("upsert")
	defer cleanupNs(t, gdb, nsName)

	body, _ := json.Marshal(map[string]string{"name": nsName})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/namespaces", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(httptest.NewRecorder(), req)

	// Add bob as viewer
	add := func(role string) {
		addBody, _ := json.Marshal(map[string]string{"user_id": "bob", "role": role})
		req2 := httptest.NewRequest(http.MethodPost, "/api/v1/namespaces/"+nsName+"/members", bytes.NewReader(addBody))
		req2.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req2)
		require.Equal(t, http.StatusOK, w.Code)
	}
	add("viewer")
	add("editor") // upsert: viewer → editor

	var member models.NamespaceMember
	err := gdb.Where("namespace = ? AND user_id = ?", nsName, "bob").First(&member).Error
	require.NoError(t, err)
	assert.Equal(t, "editor", member.Role, "role should be updated to editor via upsert")
}
