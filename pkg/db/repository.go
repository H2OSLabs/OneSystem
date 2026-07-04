package db

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/h2os/onesystem/pkg/models"
	"gorm.io/gorm"
)

// ResourceRepository provides CRUD operations for resources
type ResourceRepository struct {
	db *gorm.DB
}

// NewResourceRepository creates a new resource repository
func NewResourceRepository(db *gorm.DB) *ResourceRepository {
	return &ResourceRepository{db: db}
}

// GormDB returns the underlying *gorm.DB, e.g. for running transactions.
func (r *ResourceRepository) GormDB() *gorm.DB {
	return r.db
}

// Create creates a new resource
func (r *ResourceRepository) Create(resource *models.Resource) error {
	return r.db.Create(resource).Error
}

// GetByKindAndName retrieves a resource by kind, name, and namespace
func (r *ResourceRepository) GetByKindAndName(kind, name string, namespace ...string) (*models.Resource, error) {
	var resource models.Resource
	ns := "default"
	if len(namespace) > 0 && namespace[0] != "" {
		ns = namespace[0]
	}
	// Case-insensitive kind match, scoped to namespace
	err := r.db.Where("LOWER(kind) = ? AND metadata->>'name' = ? AND COALESCE(metadata->>'namespace', 'default') = ?", strings.ToLower(kind), name, ns).First(&resource).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("resource %s/%s not found in namespace %s", kind, name, ns)
		}
		return nil, err
	}
	return &resource, nil
}

// Update updates an existing resource
func (r *ResourceRepository) Update(resource *models.Resource) error {
	return r.db.Save(resource).Error
}

// Delete deletes a resource by kind, name, and namespace
func (r *ResourceRepository) Delete(kind, name string, namespace ...string) error {
	ns := "default"
	if len(namespace) > 0 && namespace[0] != "" {
		ns = namespace[0]
	}
	// Case-insensitive kind match, scoped to namespace
	result := r.db.Where("LOWER(kind) = ? AND metadata->>'name' = ? AND COALESCE(metadata->>'namespace', 'default') = ?", strings.ToLower(kind), name, ns).Delete(&models.Resource{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return fmt.Errorf("resource %s/%s not found in namespace %s", kind, name, ns)
	}
	return nil
}

// List lists resources with optional filters
func (r *ResourceRepository) List(kind string, filters map[string]interface{}, page, size int, orderBy ...string) (*models.ResourceList, error) {
	var resources []models.Resource
	var total int64

	query := r.db.Model(&models.Resource{})

	// Filter by kind if specified (case-insensitive)
	if kind != "" && kind != "*" {
		query = query.Where("LOWER(kind) = ?", strings.ToLower(kind))
	}

	// Apply metadata filters
	for key, value := range filters {
		switch key {
		case "owner":
			query = query.Where("metadata->>'owner' = ?", value)
		case "name":
			query = query.Where("metadata->>'name' = ?", value)
		case "namespace":
			query = query.Where("COALESCE(metadata->>'namespace', 'default') = ?", value)
		case "_namespaces_in":
			if nsList, ok := value.([]string); ok && len(nsList) > 0 {
				query = query.Where("COALESCE(metadata->>'namespace', 'default') IN ?", nsList)
			}
		default:
			// Handle label filters
			if strValue, ok := value.(string); ok {
				query = query.Where("metadata->'labels'->? = ?", key, fmt.Sprintf("\"%s\"", strValue))
			}
		}
	}

	// Count total
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	// Apply ordering
	for _, clause := range orderBy {
		query = query.Order(clause)
	}

	// Apply pagination
	offset := (page - 1) * size
	if err := query.Offset(offset).Limit(size).Find(&resources).Error; err != nil {
		return nil, err
	}

	return &models.ResourceList{
		Items: resources,
		Total: total,
		Page:  page,
		Size:  size,
	}, nil
}

// Search searches resources using JSONB queries
func (r *ResourceRepository) Search(kind string, metadataQuery, specQuery map[string]interface{}, page, size int) (*models.ResourceList, error) {
	var resources []models.Resource
	var total int64

	query := r.db.Model(&models.Resource{})

	// Filter by kind if specified (case-insensitive)
	if kind != "" && kind != "*" {
		query = query.Where("LOWER(kind) = ?", strings.ToLower(kind))
	}

	// Apply metadata queries using @> operator (contains)
	if len(metadataQuery) > 0 {
		for key, value := range metadataQuery {
			jsonQuery := fmt.Sprintf(`{"metadata": {"%s": "%v"}}`, key, value)
			query = query.Where("metadata @> ?::jsonb", jsonQuery)
		}
	}

	// Apply spec queries
	if len(specQuery) > 0 {
		for key, value := range specQuery {
			query = query.Where("spec->? = ?", key, fmt.Sprintf("\"%v\"", value))
		}
	}

	// Count total
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	// Apply pagination
	offset := (page - 1) * size
	if err := query.Offset(offset).Limit(size).Find(&resources).Error; err != nil {
		return nil, err
	}

	return &models.ResourceList{
		Items: resources,
		Total: total,
		Page:  page,
		Size:  size,
	}, nil
}

// SearchWithSpecOperators searches resources using metadata filters and spec filters with operators.
func (r *ResourceRepository) SearchWithSpecOperators(
	kind string,
	filters map[string]interface{},
	specFilters map[string]string,
	specOperators map[string]string,
	page, size int,
	orderBy ...string,
) (*models.ResourceList, error) {
	var resources []models.Resource
	var total int64

	query := r.db.Model(&models.Resource{})

	// Filter by kind if specified (case-insensitive)
	if kind != "" && kind != "*" {
		query = query.Where("LOWER(kind) = ?", strings.ToLower(kind))
	}

	for key, value := range filters {
		switch key {
		case "owner":
			query = query.Where("metadata->>'owner' = ?", value)
		case "name":
			query = query.Where("metadata->>'name' = ?", value)
		case "namespace":
			query = query.Where("COALESCE(metadata->>'namespace', 'default') = ?", value)
		case "_namespaces_in":
			if nsList, ok := value.([]string); ok && len(nsList) > 0 {
				query = query.Where("COALESCE(metadata->>'namespace', 'default') IN ?", nsList)
			}
		default:
			if strValue, ok := value.(string); ok {
				query = query.Where("metadata->'labels'->? = ?", key, fmt.Sprintf("\"%s\"", strValue))
			}
		}
	}

	for key, value := range specFilters {
		op := specOperators[key]
		if op == "" {
			op = "="
		}

		// Build JSONB accessor for nested keys (OS-05).
		// e.g. "pricing.unit_price" → spec->'pricing'->>'unit_price'
		accessor := buildJSONBAccessor("spec", key)

		if numericValue, err := strconv.ParseFloat(value, 64); err == nil {
			query = query.Where(fmt.Sprintf("(%s)::numeric %s ?", accessor, op), numericValue)
			continue
		}

		switch op {
		case "=", "!=":
			operator := "="
			if op == "!=" {
				operator = "<>"
			}
			query = query.Where(fmt.Sprintf("%s %s ?", accessor, operator), value)
		case "~":
			query = query.Where(fmt.Sprintf("%s LIKE ?", accessor), fmt.Sprintf("%%%s%%", value))
		default:
			return nil, fmt.Errorf("invalid operator %s for non-numeric spec.%s", op, key)
		}
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	// Apply ordering
	for _, clause := range orderBy {
		query = query.Order(clause)
	}

	offset := (page - 1) * size
	if err := query.Offset(offset).Limit(size).Find(&resources).Error; err != nil {
		return nil, err
	}

	return &models.ResourceList{
		Items: resources,
		Total: total,
		Page:  page,
		Size:  size,
	}, nil
}

// GetByOwner retrieves all resources owned by a specific user
func (r *ResourceRepository) GetByOwner(owner string, page, size int) (*models.ResourceList, error) {
	var resources []models.Resource
	var total int64

	query := r.db.Model(&models.Resource{}).Where("metadata->>'owner' = ?", owner)

	// Count total
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	// Apply pagination
	offset := (page - 1) * size
	if err := query.Offset(offset).Limit(size).Find(&resources).Error; err != nil {
		return nil, err
	}

	return &models.ResourceList{
		Items: resources,
		Total: total,
		Page:  page,
		Size:  size,
	}, nil
}

// FindUserByIdentifier resolves a user identifier to a User resource.
// Accepted identifiers (tried in order): OneAuth UUID, username, email, phone number.
// Returns nil, gorm.ErrRecordNotFound when no matching user exists.
func (r *ResourceRepository) FindUserByIdentifier(identifier string) (*models.Resource, error) {
	var resource models.Resource
	err := r.db.Where(
		"LOWER(kind) = 'user' AND (spec->>'oneauth_id' = ? OR metadata->>'name' = ? OR spec->>'email' = ? OR spec->>'phone' = ?)",
		identifier, identifier, identifier, identifier,
	).First(&resource).Error
	if err != nil {
		return nil, err
	}
	return &resource, nil
}

// buildJSONBAccessor converts a dotted key path into a PostgreSQL JSONB accessor.
// e.g. buildJSONBAccessor("spec", "pricing.unit_price") → "spec->'pricing'->>'unit_price'"
// e.g. buildJSONBAccessor("spec", "cpu") → "spec->>'cpu'"
func buildJSONBAccessor(column, key string) string {
	parts := strings.Split(key, ".")
	if len(parts) == 1 {
		return fmt.Sprintf("%s->>'%s'", column, parts[0])
	}
	// Navigate intermediate keys with -> and final key with ->>
	expr := column
	for i, part := range parts {
		if i == len(parts)-1 {
			expr += fmt.Sprintf("->>'%s'", part)
		} else {
			expr += fmt.Sprintf("->'%s'", part)
		}
	}
	return expr
}

// FindByMachineToken finds a resource by its machine token stored in status.machineToken.
func (r *ResourceRepository) FindByMachineToken(token string) (*models.Resource, error) {
	var resource models.Resource
	err := r.db.Where("status->>'machineToken' = ?", token).First(&resource).Error
	if err != nil {
		return nil, err
	}
	return &resource, nil
}

// FindAgentBootstrapToken finds an unused, non-expired AgentToken resource by token value.
func (r *ResourceRepository) FindAgentBootstrapToken(token string) (*models.Resource, error) {
	var resource models.Resource
	err := r.db.Where(
		"LOWER(kind) = 'agenttoken' AND spec->>'token' = ? AND (spec->>'used' IS NULL OR spec->>'used' = 'false')",
		token,
	).First(&resource).Error
	if err != nil {
		return nil, err
	}
	return &resource, nil
}

// MarkBootstrapTokenUsed marks an AgentToken resource as used.
func (r *ResourceRepository) MarkBootstrapTokenUsed(tokenResourceID string) error {
	return r.db.Model(&models.Resource{}).Where("id = ?", tokenResourceID).
		Update("spec", gorm.Expr("jsonb_set(spec, '{used}', '\"true\"')")).Error
}

// CheckExists checks if a resource exists within a namespace
func (r *ResourceRepository) CheckExists(kind, name string, namespace ...string) (bool, error) {
	ns := "default"
	if len(namespace) > 0 && namespace[0] != "" {
		ns = namespace[0]
	}
	var count int64
	// Case-insensitive kind, scoped to namespace
	err := r.db.Model(&models.Resource{}).
		Where("LOWER(kind) = ? AND metadata->>'name' = ? AND COALESCE(metadata->>'namespace', 'default') = ?", strings.ToLower(kind), name, ns).
		Count(&count).Error
	return count > 0, err
}
