package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/h2os/onesystem/pkg/db"
	"github.com/h2os/onesystem/pkg/eventbus"
	"github.com/h2os/onesystem/pkg/models"
	"github.com/h2os/onesystem/pkg/oneql"
	"gorm.io/gorm"
)

// ResourceHandler handles resource-related HTTP requests
type ResourceHandler struct {
	repo          *db.ResourceRepository
	nsRepo        *db.NamespaceRepository
	secretManager interface {
		ProcessSecretResource(resource map[string]interface{}) error
		DecryptMap(data map[string]interface{}) (map[string]string, error)
	}
	bus eventbus.Bus
}

// NewResourceHandler creates a new resource handler
func NewResourceHandler(
	repo *db.ResourceRepository,
	nsRepo *db.NamespaceRepository,
	secretManager interface {
		ProcessSecretResource(resource map[string]interface{}) error
		DecryptMap(data map[string]interface{}) (map[string]string, error)
	},
	bus eventbus.Bus,
) *ResourceHandler {
	return &ResourceHandler{
		repo:          repo,
		nsRepo:        nsRepo,
		secretManager: secretManager,
		bus:           bus,
	}
}

// resolveKind maps the lowercase URL :resource parameter to its canonical
// PascalCase Kind using the Kind registry.  Returns (kind, true) on success
// or writes a 404 response and returns ("", false).
func resolveKind(c *gin.Context) (string, bool) {
	resParam := c.Param("resource")
	if models.IsWildcard(resParam) {
		return "*", true
	}
	kind, ok := models.ResourceToKind(resParam)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": fmt.Sprintf("unknown resource type: %s", resParam)})
		return "", false
	}
	return kind, true
}

// CreateResource handles POST /{resource}
// Supports upsert: if resource exists in same namespace, update it
func (h *ResourceHandler) CreateResource(c *gin.Context) {
	kind, ok := resolveKind(c)
	if !ok {
		return
	}

	resource, metadata, err := h.parseResourceRequest(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("invalid request body: %v", err)})
		return
	}

	// Validate body kind is a registered PascalCase Kind
	if !models.IsValidKind(resource.Kind) {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("invalid kind: %q (must be PascalCase, e.g. Secret, VM, BareMetalServer)", resource.Kind)})
		return
	}

	// Validate kind in URL matches kind in body
	if resource.Kind != kind {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("URL resource type %q does not match body kind %q", c.Param("resource"), resource.Kind)})
		return
	}

	// Ensure metadata exists
	if metadata == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "metadata is required"})
		return
	}

	// Get resource name
	name, ok := metadata["name"].(string)
	if !ok || name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "metadata.name is required"})
		return
	}

	// Get current user's OneAuth UUID from context
	userIDVal, ok := c.Get("user_id")
	if !ok || userIDVal == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required to create resources"})
		return
	}

	userID, ok := userIDVal.(string)
	if !ok || userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid user identity"})
		return
	}

	// Determine namespace: from YAML metadata > from query param > default to user-<userID>
	namespace := ""
	if ns, ok := metadata["namespace"].(string); ok && ns != "" {
		namespace = ns
	} else if ns := c.Query("namespace"); ns != "" {
		namespace = ns
	} else {
		namespace = "user-" + userID
	}
	metadata["namespace"] = namespace

	// Check write permission for non-personal namespaces
	if !db.IsPersonalNamespace(namespace, userID) {
		if !h.isGlobalAdmin(c) {
			canWrite, err := h.nsRepo.CanWrite(userID, namespace)
			if err != nil || !canWrite {
				c.JSON(http.StatusForbidden, gin.H{"error": fmt.Sprintf("you need editor or admin role in namespace '%s' to create resources", namespace)})
				return
			}
		}
	}

	// Set owner in metadata (using OneAuth UUID)
	metadata["owner"] = userID
	resource.Metadata = metadata

	// Allocation Kind: delegate to specialised handler (validation + capacity tx).
	if kind == "Allocation" {
		h.handleAllocationCreate(c, &resource)
		return
	}

	// Check if resource already exists in this namespace (upsert logic)
	existingResource, _ := h.repo.GetByKindAndName(kind, name, namespace)
	if existingResource != nil {
		// Upsert: update if owned by same user
		if !h.ensureAccess(c, existingResource, accessWrite) {
			return
		}
		// Preserve ID and ownership
		resource.ID = existingResource.ID
		metadata["owner"] = existingResource.Metadata["owner"]
		resource.Metadata = metadata

		if err := h.repo.Update(&resource); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("failed to update resource: %v", err)})
			return
		}

		if h.bus != nil {
			_ = h.bus.Publish(c.Request.Context(), "resource.updated", &resource)
		}
		publishAudit(c, h.bus, "update", resource.Kind, resource.GetName(), resource.GetNamespace(), nil)
		c.JSON(http.StatusOK, resource)
		return
	}

	// Create new resource
	if err := h.repo.Create(&resource); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("failed to create resource: %v", err)})
		return
	}

	// Publish event
	if h.bus != nil {
		_ = h.bus.Publish(c.Request.Context(), "resource.created", &resource)
	}
	publishAudit(c, h.bus, "create", resource.Kind, resource.GetName(), resource.GetNamespace(), nil)

	c.JSON(http.StatusCreated, resource)
}

// GetResource handles GET /{resource}/{name}
func (h *ResourceHandler) GetResource(c *gin.Context) {
	kind, ok := resolveKind(c)
	if !ok {
		return
	}
	name := c.Param("name")
	namespace := c.DefaultQuery("namespace", "")

	// Get fields filter (comma-separated)
	fieldsParam := c.Query("fields")
	var fields []string
	if fieldsParam != "" {
		fields = strings.Split(fieldsParam, ",")
		for i := range fields {
			fields[i] = strings.TrimSpace(fields[i])
		}
	}

	// Try namespace-scoped lookup, fall back to user's accessible namespaces
	var resource *models.Resource
	var err error
	if namespace != "" {
		resource, err = h.repo.GetByKindAndName(kind, name, namespace)
	} else {
		// Try default namespace first, then without namespace constraint
		resource, err = h.repo.GetByKindAndName(kind, name)
	}
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	if !h.ensureOwnerOrAdmin(c, resource) {
		return
	}

	// Handle Secret decryption with strict permission check
	if kind == "Secret" && h.shouldDecrypt(c) {
		if !h.canDecryptSecret(c, resource) {
			c.JSON(http.StatusForbidden, gin.H{"error": "you don't have permission to decrypt this Secret (owner-only access)"})
			return
		}
		h.decryptResourceData(resource)
	}

	// Always strip internal storage keys (e.g. __sops__) before returning.
	if kind == "Secret" {
		sanitizeSecretData(resource)
	}

	// Apply fields filtering if requested
	if len(fields) > 0 {
		c.JSON(http.StatusOK, filterFields(resource, fields))
		return
	}

	c.JSON(http.StatusOK, resource)
}

// UpdateResource handles PUT /{resource}/{name}
func (h *ResourceHandler) UpdateResource(c *gin.Context) {
	kind, ok := resolveKind(c)
	if !ok {
		return
	}
	name := c.Param("name")
	namespace := c.DefaultQuery("namespace", "")

	// Get existing resource (namespace-scoped if specified)
	var existingResource *models.Resource
	var err error
	if namespace != "" {
		existingResource, err = h.repo.GetByKindAndName(kind, name, namespace)
	} else {
		existingResource, err = h.repo.GetByKindAndName(kind, name)
	}
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	if !h.ensureAccess(c, existingResource, accessWrite) {
		return
	}

	updatedResource, metadata, err := h.parseResourceRequest(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("invalid request body: %v", err)})
		return
	}

	// Validate kind and name match
	if updatedResource.Kind != kind {
		c.JSON(http.StatusBadRequest, gin.H{"error": "kind cannot be changed"})
		return
	}

	updatedName, ok := updatedResource.Metadata["name"].(string)
	if !ok || updatedName != name {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name cannot be changed"})
		return
	}

	// Preserve ID and ownership
	updatedResource.ID = existingResource.ID
	metadata["owner"] = existingResource.Metadata["owner"]
	updatedResource.Metadata = metadata

	// Allocation Kind: delegate phase transition + capacity logic.
	if kind == "Allocation" {
		if h.handleAllocationUpdate(c, existingResource, &updatedResource) {
			return // response already sent
		}
	}

	// Update resource
	if err := h.repo.Update(&updatedResource); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("failed to update resource: %v", err)})
		return
	}

	// Publish event
	if h.bus != nil {
		_ = h.bus.Publish(c.Request.Context(), "resource.updated", &updatedResource)
	}
	publishAudit(c, h.bus, "update", updatedResource.Kind, updatedResource.GetName(), updatedResource.GetNamespace(), nil)

	c.JSON(http.StatusOK, updatedResource)
}

// DeleteResource handles DELETE /{resource}/{name}
func (h *ResourceHandler) DeleteResource(c *gin.Context) {
	kind, ok := resolveKind(c)
	if !ok {
		return
	}
	name := c.Param("name")
	namespace := c.DefaultQuery("namespace", "")

	// Verify existence and ownership
	var existingResource *models.Resource
	var err error
	if namespace != "" {
		existingResource, err = h.repo.GetByKindAndName(kind, name, namespace)
	} else {
		existingResource, err = h.repo.GetByKindAndName(kind, name)
	}
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			c.JSON(http.StatusNotFound, gin.H{"error": "resource not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("failed to get resource: %v", err)})
		return
	}

	// Check ownership — ensureAccess already writes the 403 response.
	if !h.ensureAccess(c, existingResource, accessDelete) {
		return
	}

	// Allocation Kind: restore capacity if phase was active before deleting.
	if kind == "Allocation" {
		phase := statusStr(existingResource.Status, "phase")
		if phase == models.PhaseActive {
			ref := specMap(existingResource.Spec, "resource_ref")
			if ref != nil {
				refKind, _ := ref["kind"].(string)
				refName, _ := ref["name"].(string)
				refNS, _ := ref["namespace"].(string)
				_ = h.repo.GormDB().Transaction(func(tx *gorm.DB) error {
					var refResource models.Resource
					err := tx.Where(
						"LOWER(kind) = ? AND metadata->>'name' = ? AND COALESCE(metadata->>'namespace', 'default') = ?",
						strings.ToLower(refKind), refName, refNS,
					).First(&refResource).Error
					if err != nil {
						return nil // ref resource gone, skip
					}
					return restoreCapacity(tx, &refResource, existingResource.Spec)
				})
			}
		}
	}

	// Delete resource (using the resource's actual namespace)
	resNs := existingResource.GetNamespace()
	if err := h.repo.Delete(kind, name, resNs); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("failed to delete resource: %v", err)})
		return
	}

	// Publish event
	if h.bus != nil {
		_ = h.bus.Publish(c.Request.Context(), "resource.deleted", existingResource)
	}
	publishAudit(c, h.bus, "delete", existingResource.Kind, existingResource.GetName(), existingResource.GetNamespace(), nil)

	c.Status(http.StatusNoContent)
}

// MoveResource handles POST /{resource}/{name}/move
// Moves a resource to a different namespace.
// The caller must be the owner (or admin) of the resource AND have editor+ in the target namespace.
func (h *ResourceHandler) MoveResource(c *gin.Context) {
	kind, ok := resolveKind(c)
	if !ok {
		return
	}
	name := c.Param("name")

	var req struct {
		ToNamespace   string `json:"to_namespace" binding:"required"`
		FromNamespace string `json:"from_namespace"` // optional hint
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("invalid request body: %v", err)})
		return
	}

	// Locate the resource
	var resource *models.Resource
	var err error
	if req.FromNamespace != "" {
		resource, err = h.repo.GetByKindAndName(kind, name, req.FromNamespace)
	} else {
		resource, err = h.repo.GetByKindAndName(kind, name)
	}
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": fmt.Sprintf("resource %s/%s not found", kind, name)})
		return
	}

	// Must own (or be admin) the resource to move it
	if !h.ensureAccess(c, resource, accessWrite) {
		return
	}

	userID := c.GetString("user_id")

	// Check write access to target namespace
	if !db.IsPersonalNamespace(req.ToNamespace, userID) && !h.isGlobalAdmin(c) {
		canWrite, err := h.nsRepo.CanWrite(userID, req.ToNamespace)
		if err != nil || !canWrite {
			c.JSON(http.StatusForbidden, gin.H{"error": fmt.Sprintf("you need editor or admin role in namespace '%s'", req.ToNamespace)})
			return
		}
	}

	fromNamespace := resource.GetNamespace()
	if fromNamespace == req.ToNamespace {
		c.JSON(http.StatusBadRequest, gin.H{"error": "resource is already in the target namespace"})
		return
	}

	// Update namespace in metadata and persist
	resource.Metadata["namespace"] = req.ToNamespace
	if err := h.repo.Update(resource); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("failed to move resource: %v", err)})
		return
	}

	if h.bus != nil {
		_ = h.bus.Publish(c.Request.Context(), "resource.updated", resource)
	}

	c.JSON(http.StatusOK, gin.H{
		"message":        fmt.Sprintf("%s/%s moved from '%s' to '%s'", kind, name, fromNamespace, req.ToNamespace),
		"from_namespace": fromNamespace,
		"to_namespace":   req.ToNamespace,
		"resource":       resource,
	})
}

// SearchRequest represents a search request
type SearchRequest struct {
	Kind          string `json:"kind"`
	Query         string `json:"q"`
	Page          int    `json:"page"`
	Size          int    `json:"size"`
	Decrypt       bool   `json:"decrypt"`
	Namespace     string `json:"namespace,omitempty"`
	AllNamespaces bool   `json:"all_namespaces,omitempty"`
}

// SearchResources handles POST /resources/search
func (h *ResourceHandler) SearchResources(c *gin.Context) {
	var req SearchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("invalid request body: %v", err)})
		return
	}

	// Normalize kind: accept resource name ("secrets") or Kind ("Secret")
	if req.Kind != "" {
		if kind, ok := models.ResourceToKind(req.Kind); ok {
			req.Kind = kind
		}
		// Also try lowercased input → resource → Kind (e.g. "secret" → "secrets" → "Secret")
		if !models.IsValidKind(req.Kind) {
			if resource, ok := models.ResolveAlias(req.Kind); ok {
				if kind, ok2 := models.ResourceToKind(resource); ok2 {
					req.Kind = kind
				}
			}
		}
	}

	// Set defaults
	if req.Page == 0 {
		req.Page = 1
	}
	if req.Size == 0 {
		req.Size = 20
	}
	if req.Size > 100 {
		req.Size = 100
	}

	// Parse OneQL query
	parser := oneql.NewParser()
	query, err := parser.Parse(req.Query)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("invalid query: %v", err)})
		return
	}

	// Convert to repository filters
	filters := query.ToRepositoryFilters()

	// If namespace is specified in the request, add it to filters.
	if req.Namespace != "" {
		filters["namespace"] = req.Namespace
	}

	// all_namespaces: skip namespace filtering for global admins.
	if req.AllNamespaces {
		filters["_all_namespaces"] = true
	}

	// Apply owner-based filtering (RBAC)
	h.applyOwnerFilter(c, filters)

	// Build sort clauses from OneQL --sort
	orderBy := query.ToOrderClauses()

	// Execute search
	var result *models.ResourceList
	if query.HasSpecFilters() {
		operators := make(map[string]string)
		for key, op := range query.Operators {
			operators[key] = string(op)
		}
		result, err = h.repo.SearchWithSpecOperators(req.Kind, filters, query.SpecFilters, operators, req.Page, req.Size, orderBy...)
	} else {
		result, err = h.repo.List(req.Kind, filters, req.Page, req.Size, orderBy...)
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("search failed: %v", err)})
		return
	}

	if models.IsValidKind(req.Kind) && req.Kind == "Secret" {
		if req.Decrypt {
			h.decryptResourceList(c, result)
		} else {
			for i := range result.Items {
				sanitizeSecretData(&result.Items[i])
			}
		}
	}

	if len(query.Fields) > 0 {
		c.JSON(http.StatusOK, h.filterResourceList(result, query.Fields))
		return
	}

	c.JSON(http.StatusOK, result)
}

// ListResources handles GET /{resource} with query parameters
func (h *ResourceHandler) ListResources(c *gin.Context) {
	kind, ok := resolveKind(c)
	if !ok {
		return
	}

	// Get pagination params
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "20"))
	if size > 100 {
		size = 100
	}

	// Get fields filter (comma-separated)
	fieldsParam := c.Query("fields")
	var fields []string
	if fieldsParam != "" {
		fields = strings.Split(fieldsParam, ",")
		// Trim whitespace
		for i := range fields {
			fields[i] = strings.TrimSpace(fields[i])
		}
	}

	// Build filters from query params
	filters := make(map[string]interface{})
	for key, values := range c.Request.URL.Query() {
		if key != "page" && key != "size" && key != "fields" && key != "decrypt" && key != "all_namespaces" && len(values) > 0 {
			// Handle label filters
			if strings.HasPrefix(key, "label.") {
				labelKey := strings.TrimPrefix(key, "label.")
				filters[labelKey] = values[0]
			} else {
				filters[key] = values[0]
			}
		}
	}

	// all_namespaces: skip namespace filtering for global admins.
	if c.Query("all_namespaces") == "true" {
		filters["_all_namespaces"] = true
	}

	// Apply owner-based filtering (RBAC)
	h.applyOwnerFilter(c, filters)

	// Execute query
	result, err := h.repo.List(kind, filters, page, size)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("failed to list resources: %v", err)})
		return
	}

	if kind == "Secret" {
		// decryptResourceList also calls sanitizeSecretData per item.
		// When decrypt is not requested we still need to sanitize.
		if h.shouldDecrypt(c) {
			h.decryptResourceList(c, result)
		} else {
			for i := range result.Items {
				sanitizeSecretData(&result.Items[i])
			}
		}
	}

	// Apply fields filtering if requested
	if len(fields) > 0 {
		c.JSON(http.StatusOK, h.filterResourceList(result, fields))
		return
	}

	c.JSON(http.StatusOK, result)
}

// HealthCheck handles GET /health
func (h *ResourceHandler) HealthCheck(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status":  "healthy",
		"version": "v1.0.0",
	})
}

// filterFields filters resource fields based on requested fields
func filterFields(resource *models.Resource, fields []string) map[string]interface{} {
	if len(fields) == 0 {
		// Return all fields
		data, _ := json.Marshal(resource)
		var result map[string]interface{}
		json.Unmarshal(data, &result)
		return result
	}

	result := make(map[string]interface{})
	data, _ := json.Marshal(resource)
	var fullResource map[string]interface{}
	json.Unmarshal(data, &fullResource)

	for _, field := range fields {
		if value, ok := fullResource[field]; ok {
			result[field] = value
		}
	}

	return result
}

func (h *ResourceHandler) parseResourceRequest(c *gin.Context) (models.Resource, map[string]interface{}, error) {
	var raw map[string]interface{}
	if err := c.ShouldBindJSON(&raw); err != nil {
		return models.Resource{}, nil, err
	}

	if kind, ok := raw["kind"].(string); !ok || kind == "" {
		return models.Resource{}, nil, fmt.Errorf("kind is required")
	}

	metadata, ok := raw["metadata"].(map[string]interface{})
	if !ok {
		return models.Resource{}, nil, fmt.Errorf("metadata is required")
	}

	if rawKind, ok := raw["kind"].(string); ok && rawKind == "Secret" && h.secretManager != nil {
		if err := h.secretManager.ProcessSecretResource(raw); err != nil {
			return models.Resource{}, nil, err
		}
	}

	payload, err := json.Marshal(raw)
	if err != nil {
		return models.Resource{}, nil, err
	}

	var resource models.Resource
	if err := json.Unmarshal(payload, &resource); err != nil {
		return models.Resource{}, nil, err
	}

	return resource, metadata, nil
}

// isGlobalAdmin returns true if the user has admin or superadmin role.
func (h *ResourceHandler) isGlobalAdmin(c *gin.Context) bool {
	userRole, _ := c.Get("user_role")
	return userRole == "admin" || userRole == "superadmin"
}

// accessLevel represents the type of operation being performed on a resource.
type accessLevel int

const (
	accessRead   accessLevel = iota // viewer+ in namespace
	accessWrite                     // editor+ in namespace
	accessDelete                    // admin in namespace
)

// ensureOwnerOrAdmin checks whether the caller may read/write the given resource.
// For resources in a shared namespace, namespace membership (any role) is also accepted.
// Uses OneAuth UUID (user_id) for all identity comparisons.
func (h *ResourceHandler) ensureOwnerOrAdmin(c *gin.Context, resource *models.Resource) bool {
	return h.ensureAccess(c, resource, accessRead)
}

// ensureAccess checks whether the caller has the required access level for the resource.
//   - Owner always has full access (read/write/delete).
//   - For shared namespaces, the required namespace role depends on access level:
//     accessRead   → viewer+  (any member)
//     accessWrite  → editor+
//     accessDelete → admin
func (h *ResourceHandler) ensureAccess(c *gin.Context, resource *models.Resource, level accessLevel) bool {
	userIDVal, ok := c.Get("user_id")
	if !ok || userIDVal == nil {
		c.JSON(http.StatusForbidden, gin.H{"error": "user not authenticated"})
		return false
	}

	userID, ok := userIDVal.(string)
	if !ok || userID == "" {
		c.JSON(http.StatusForbidden, gin.H{"error": "invalid user identity"})
		return false
	}

	if h.isGlobalAdmin(c) {
		return true
	}

	// Owner always has full access (compared by UUID)
	if resource.GetOwner() == userID {
		return true
	}

	// Check namespace membership with role-based access control
	ns := resource.GetNamespace()
	if h.nsRepo != nil && !db.IsPersonalNamespace(ns, userID) {
		switch level {
		case accessRead:
			isMember, err := h.nsRepo.IsMember(userID, ns)
			if err == nil && isMember {
				return true
			}
		case accessWrite:
			canWrite, err := h.nsRepo.CanWrite(userID, ns)
			if err == nil && canWrite {
				return true
			}
		case accessDelete:
			canDelete, err := h.nsRepo.CanDelete(userID, ns)
			if err == nil && canDelete {
				return true
			}
		}
	}

	c.JSON(http.StatusForbidden, gin.H{"error": "you don't have permission to access this resource"})
	return false
}

// applyOwnerFilter applies namespace-scoped filtering based on user role and membership.
// - SuperAdmin / Admin : no filter (see all namespaces)
// - User with explicit ?namespace=X : allowed only if member of X
// - User with no namespace specified : default to personal namespace
// Uses OneAuth UUID (user_id) for all identity comparisons.
func (h *ResourceHandler) applyOwnerFilter(c *gin.Context, filters map[string]interface{}) {
	userIDVal, ok := c.Get("user_id")
	if !ok || userIDVal == nil {
		return
	}

	userID, ok := userIDVal.(string)
	if !ok || userID == "" {
		return
	}

	// all_namespaces: admins see everything; regular users see personal + member namespaces.
	if _, allNS := filters["_all_namespaces"]; allNS {
		delete(filters, "_all_namespaces") // remove sentinel before passing to DB
		if h.isGlobalAdmin(c) {
			return
		}
		// Regular user: query personal NS + all namespaces they are a member of.
		if h.nsRepo != nil {
			memberNS, _ := h.nsRepo.ListUserNamespaces(userID)
			nsList := append(memberNS, "user-"+userID)
			filters["_namespaces_in"] = nsList
			return
		}
		// Fallback if nsRepo unavailable: personal namespace only.
		filters["namespace"] = "user-" + userID
		return
	}

	if h.isGlobalAdmin(c) {
		return
	}

	// Explicit namespace requested — verify membership
	if nsVal, hasNS := filters["namespace"]; hasNS {
		ns, _ := nsVal.(string)
		if ns != "" && !db.IsPersonalNamespace(ns, userID) && h.nsRepo != nil {
			isMember, err := h.nsRepo.IsMember(userID, ns)
			if err != nil || !isMember {
				// Silently fall back to personal namespace so list returns empty rather than 403
				filters["namespace"] = "user-" + userID
			}
		}
		return
	}

	// No namespace specified: default to personal namespace
	filters["namespace"] = "user-" + userID
}

func (h *ResourceHandler) shouldDecrypt(c *gin.Context) bool {
	raw := c.DefaultQuery("decrypt", "false")
	return raw == "true" || raw == "1"
}

// canDecryptSecret checks if user can decrypt a Secret resource.
// Rules:
//   - SuperAdmin: always
//   - Owner of the Secret: always (compared by UUID)
//   - Namespace editor/admin in the Secret's shared namespace: yes
//   - Namespace viewer: no (read-only, not decrypt)
func (h *ResourceHandler) canDecryptSecret(c *gin.Context, resource *models.Resource) bool {
	if resource == nil {
		return false
	}

	userIDVal, ok := c.Get("user_id")
	if !ok || userIDVal == nil {
		return false
	}

	userID, ok := userIDVal.(string)
	if !ok || userID == "" {
		return false
	}

	userRole, _ := c.Get("user_role")
	if userRole == "superadmin" {
		return true
	}

	// Owner can always decrypt their own Secrets (compared by UUID)
	if resource.GetOwner() == userID {
		return true
	}

	// In a shared namespace, editor+ may decrypt
	ns := resource.GetNamespace()
	if h.nsRepo != nil && !db.IsPersonalNamespace(ns, userID) {
		canWrite, err := h.nsRepo.CanWrite(userID, ns)
		if err == nil && canWrite {
			return true
		}
	}

	return false
}

func (h *ResourceHandler) decryptResourceData(resource *models.Resource) {
	if h.secretManager == nil || resource == nil {
		return
	}

	if resource.Data == nil || len(resource.Data) == 0 {
		return
	}
	dataMap := map[string]interface{}(resource.Data)

	decrypted, err := h.secretManager.DecryptMap(dataMap)
	if err != nil {
		return
	}

	decoded := make(map[string]interface{}, len(decrypted))
	for key, value := range decrypted {
		decoded[key] = value
	}
	resource.Data = models.JSONB(decoded)
}

// sanitizeSecretData removes internal storage keys (prefixed with __) from
// a Secret's data field before returning it to the caller. This ensures that
// SOPS key-wrapping metadata stored in data["__sops__"] is never exposed via
// the API, regardless of whether decryption was requested.
func sanitizeSecretData(resource *models.Resource) {
	if resource == nil || resource.Data == nil {
		return
	}
	for k := range resource.Data {
		if strings.HasPrefix(k, "__") {
			delete(resource.Data, k)
		}
	}
}

// decryptResourceList decrypts all resources in a list, applying permission checks
// According to MVP 3.4 Secret Policy: only decrypt Secrets owned by the current user
func (h *ResourceHandler) decryptResourceList(c *gin.Context, result *models.ResourceList) {
	if result == nil {
		return
	}
	for i := range result.Items {
		if h.canDecryptSecret(c, &result.Items[i]) {
			h.decryptResourceData(&result.Items[i])
		}
		// Always strip internal storage keys regardless of decryption.
		sanitizeSecretData(&result.Items[i])
	}
}

func (h *ResourceHandler) filterResourceList(result *models.ResourceList, fields []string) gin.H {
	items := make([]map[string]interface{}, 0, len(result.Items))
	for i := range result.Items {
		items = append(items, filterFields(&result.Items[i], fields))
	}
	return gin.H{
		"items": items,
		"total": result.Total,
		"page":  result.Page,
		"size":  result.Size,
	}
}
