package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"

	"github.com/gin-gonic/gin"
	"github.com/h2os/onesystem/pkg/db"
	"github.com/h2os/onesystem/pkg/eventbus"
	"github.com/h2os/onesystem/pkg/models"
	"gorm.io/gorm"
)

// uuidRE matches the canonical UUID format (8-4-4-4-12 hex digits, case-insensitive).
var uuidRE = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// NamespaceHandler handles namespace-related HTTP requests
type NamespaceHandler struct {
	db   *gorm.DB
	bus  eventbus.Bus
	repo *db.ResourceRepository
}

// NewNamespaceHandler creates a new namespace handler
func NewNamespaceHandler(gormDB *gorm.DB, bus eventbus.Bus, repo *db.ResourceRepository) *NamespaceHandler {
	return &NamespaceHandler{db: gormDB, bus: bus, repo: repo}
}

// resolveUserUUID converts any user identifier to the canonical OneAuth UUID.
// Accepted formats: OneAuth UUID, username, email address, phone number.
// The lookup relies on User resources provisioned by ensureUserExists (JIT).
func (h *NamespaceHandler) resolveUserUUID(identifier string) (string, error) {
	// Fast path: already a UUID — trust it directly.
	if uuidRE.MatchString(identifier) {
		return identifier, nil
	}

	if h.repo == nil {
		return "", fmt.Errorf("user repository not available")
	}

	userResource, err := h.repo.FindUserByIdentifier(identifier)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", fmt.Errorf("user '%s' not found; the user must log in at least once before being added as a member", identifier)
		}
		return "", fmt.Errorf("failed to look up user '%s': %w", identifier, err)
	}

	uuid, _ := userResource.Spec["oneauth_id"].(string)
	if uuid == "" {
		return "", fmt.Errorf("user '%s' has no OneAuth UUID on record", identifier)
	}
	return uuid, nil
}

// CreateNamespace handles POST /api/v1/namespaces
func (h *NamespaceHandler) CreateNamespace(c *gin.Context) {
	var req struct {
		Name string `json:"name" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("invalid request: %v", err)})
		return
	}

	userIDVal, _ := c.Get("user_id")
	owner, _ := userIDVal.(string)
	if owner == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}

	// Check if namespace already exists
	var existing models.Namespace
	if err := h.db.Where("name = ?", req.Name).First(&existing).Error; err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": fmt.Sprintf("namespace %s already exists", req.Name)})
		return
	}

	ns := models.Namespace{
		Name:  req.Name,
		Owner: owner,
	}

	if err := h.db.Create(&ns).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("failed to create namespace: %v", err)})
		return
	}

	// Add owner as admin member
	member := models.NamespaceMember{
		Namespace: req.Name,
		UserID:    owner,
		Role:      models.NamespaceRoleAdmin,
	}
	h.db.Create(&member)

	c.JSON(http.StatusCreated, ns)
}

// ListNamespaces handles GET /api/v1/namespaces
func (h *NamespaceHandler) ListNamespaces(c *gin.Context) {
	userIDVal, _ := c.Get("user_id")
	owner, _ := userIDVal.(string)
	userRole, _ := c.Get("user_role")

	var namespaces []models.Namespace

	if userRole == "admin" || userRole == "superadmin" {
		// Admin sees all namespaces
		h.db.Preload("Members").Find(&namespaces)
	} else {
		// Regular user sees namespaces they are a member of
		h.db.Preload("Members").
			Joins("JOIN namespace_members ON namespaces.name = namespace_members.namespace").
			Where("namespace_members.user_id = ?", owner).
			Find(&namespaces)
	}

	c.JSON(http.StatusOK, gin.H{
		"items": namespaces,
		"total": len(namespaces),
	})
}

// GetNamespace handles GET /api/v1/namespaces/:name
func (h *NamespaceHandler) GetNamespace(c *gin.Context) {
	name := c.Param("name")

	var ns models.Namespace
	if err := h.db.Preload("Members").Where("name = ?", name).First(&ns).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": fmt.Sprintf("namespace %s not found", name)})
		return
	}

	c.JSON(http.StatusOK, ns)
}

// AddMember handles POST /api/v1/namespaces/:name/members
func (h *NamespaceHandler) AddMember(c *gin.Context) {
	nsName := c.Param("name")

	var req struct {
		UserID string `json:"user_id" binding:"required"`
		Role   string `json:"role" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("invalid request: %v", err)})
		return
	}

	// Validate role
	if req.Role != models.NamespaceRoleViewer && req.Role != models.NamespaceRoleEditor && req.Role != models.NamespaceRoleAdmin {
		c.JSON(http.StatusBadRequest, gin.H{"error": "role must be viewer, editor, or admin"})
		return
	}

	// Check namespace exists
	var ns models.Namespace
	if err := h.db.Where("name = ?", nsName).First(&ns).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": fmt.Sprintf("namespace %s not found", nsName)})
		return
	}

	// Check caller is admin of this namespace
	userIDVal, _ := c.Get("user_id")
	caller, _ := userIDVal.(string)
	userRole, _ := c.Get("user_role")

	if userRole != "superadmin" {
		var callerMembership models.NamespaceMember
		if err := h.db.Where("namespace = ? AND user_id = ?", nsName, caller).First(&callerMembership).Error; err != nil || !callerMembership.CanManageMembers() {
			c.JSON(http.StatusForbidden, gin.H{"error": "you must be a namespace admin to manage members"})
			return
		}
	}

	// Resolve the supplied identifier to a OneAuth UUID before storing.
	// Accepted: UUID, username, email, phone number.
	memberUUID, err := h.resolveUserUUID(req.UserID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Upsert member
	member := models.NamespaceMember{
		Namespace: nsName,
		UserID:    memberUUID,
		Role:      req.Role,
	}

	result := h.db.Where("namespace = ? AND user_id = ?", nsName, memberUUID).First(&models.NamespaceMember{})
	if result.Error == nil {
		// Update existing
		h.db.Model(&models.NamespaceMember{}).
			Where("namespace = ? AND user_id = ?", nsName, memberUUID).
			Update("role", req.Role)
	} else {
		// Create new
		if err := h.db.Create(&member).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("failed to add member: %v", err)})
			return
		}
	}

	// Publish event for adapters (Incus/Teleport sync)
	if h.bus != nil {
		_ = h.bus.Publish(c.Request.Context(), "namespace.member_added", &member)
	}
	publishAudit(c, h.bus, "member_add", "NamespaceMember", member.UserID, member.Namespace, map[string]interface{}{"role": member.Role})

	c.JSON(http.StatusOK, member)
}

// RemoveMember handles DELETE /api/v1/namespaces/:name/members/:userId
func (h *NamespaceHandler) RemoveMember(c *gin.Context) {
	nsName := c.Param("name")
	userID := c.Param("userId")

	// Check caller is admin
	userIDVal, _ := c.Get("user_id")
	caller, _ := userIDVal.(string)
	userRole, _ := c.Get("user_role")

	if userRole != "superadmin" {
		var callerMembership models.NamespaceMember
		if err := h.db.Where("namespace = ? AND user_id = ?", nsName, caller).First(&callerMembership).Error; err != nil || !callerMembership.CanManageMembers() {
			c.JSON(http.StatusForbidden, gin.H{"error": "you must be a namespace admin to manage members"})
			return
		}
	}

	// Cannot remove the namespace owner
	var ns models.Namespace
	if err := h.db.Where("name = ?", nsName).First(&ns).Error; err == nil && ns.Owner == userID {
		c.JSON(http.StatusBadRequest, gin.H{"error": "cannot remove the namespace owner"})
		return
	}

	member := models.NamespaceMember{Namespace: nsName, UserID: userID}

	result := h.db.Where("namespace = ? AND user_id = ?", nsName, userID).Delete(&models.NamespaceMember{})
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "member not found"})
		return
	}

	// Publish event for adapters
	if h.bus != nil {
		_ = h.bus.Publish(c.Request.Context(), "namespace.member_removed", &member)
	}
	publishAudit(c, h.bus, "member_remove", "NamespaceMember", member.UserID, member.Namespace, nil)

	c.Status(http.StatusNoContent)
}

// DeleteNamespace handles DELETE /api/v1/namespaces/:name
func (h *NamespaceHandler) DeleteNamespace(c *gin.Context) {
	name := c.Param("name")

	// Check caller is owner or superadmin
	userIDVal, _ := c.Get("user_id")
	caller, _ := userIDVal.(string)
	userRole, _ := c.Get("user_role")

	var ns models.Namespace
	if err := h.db.Where("name = ?", name).First(&ns).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": fmt.Sprintf("namespace %s not found", name)})
		return
	}

	if ns.Owner != caller && userRole != "superadmin" {
		c.JSON(http.StatusForbidden, gin.H{"error": "only the namespace owner can delete it"})
		return
	}

	// Delete members first, then namespace
	h.db.Where("namespace = ?", name).Delete(&models.NamespaceMember{})
	h.db.Delete(&ns)

	c.Status(http.StatusNoContent)
}
