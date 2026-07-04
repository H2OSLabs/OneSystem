package models

import (
	"database/sql/driver"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// JSONB is a custom type for PostgreSQL JSONB
type JSONB map[string]interface{}

// Value implements the driver.Valuer interface
func (j JSONB) Value() (driver.Value, error) {
	if j == nil {
		return nil, nil
	}
	return json.Marshal(j)
}

// Scan implements the sql.Scanner interface
func (j *JSONB) Scan(value interface{}) error {
	if value == nil {
		*j = nil
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		return nil
	}
	return json.Unmarshal(bytes, j)
}

// Metadata represents the metadata field in KRM style
type Metadata struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Owner       string            `json:"owner"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
	ContentHash string            `json:"content_hash,omitempty"`
	Labels      map[string]string `json:"labels,omitempty"`
}

// Resource represents a generic resource in DocumentDB
type Resource struct {
	ID         string    `gorm:"type:uuid;primaryKey" json:"-"`
	APIVersion string    `gorm:"type:varchar(50);not null;default:'v1'" json:"apiVersion"`
	Kind       string    `gorm:"type:varchar(100);not null;index:idx_kind" json:"kind"`
	Metadata   JSONB     `gorm:"type:jsonb;not null;index" json:"metadata"`
	Spec       JSONB     `gorm:"type:jsonb;not null;index" json:"spec"`
	Status     JSONB     `gorm:"type:jsonb" json:"status,omitempty"`
	Data       JSONB     `gorm:"type:jsonb" json:"data,omitempty"` // For Secret resources
	CreatedAt  time.Time `gorm:"autoCreateTime" json:"-"`
	UpdatedAt  time.Time `gorm:"autoUpdateTime" json:"-"`
}

// sensitiveStatusKeys are status fields that must never be exposed via the API.
var sensitiveStatusKeys = []string{"machineToken"}

// MarshalJSON implements custom JSON serialization for Resource.
// It strips sensitive fields from status before serialization.
// This does NOT affect GORM database operations (GORM uses Value/Scan on JSONB).
func (r Resource) MarshalJSON() ([]byte, error) {
	// Create a shallow copy of status without sensitive fields
	sanitizedStatus := r.Status
	if len(r.Status) > 0 {
		sanitizedStatus = make(JSONB, len(r.Status))
		for k, v := range r.Status {
			sanitizedStatus[k] = v
		}
		for _, key := range sensitiveStatusKeys {
			delete(sanitizedStatus, key)
		}
	}

	// Use an alias to avoid infinite recursion
	type ResourceAlias Resource
	return json.Marshal(&struct {
		ResourceAlias
		Status JSONB `json:"status,omitempty"`
	}{
		ResourceAlias: ResourceAlias(r),
		Status:        sanitizedStatus,
	})
}

// TableName overrides the default table name
func (Resource) TableName() string {
	return "resources"
}

// BeforeCreate hook to generate UUID and set metadata timestamps
func (r *Resource) BeforeCreate(tx *gorm.DB) error {
	if r.ID == "" {
		r.ID = uuid.New().String()
	}

	// Ensure metadata exists
	if r.Metadata == nil {
		r.Metadata = make(JSONB)
	}

	// Set metadata.id
	r.Metadata["id"] = r.ID

	// Set timestamps in metadata
	now := time.Now()
	r.Metadata["created_at"] = now.Format(time.RFC3339)
	r.Metadata["updated_at"] = now.Format(time.RFC3339)

	// Ensure name and owner exist
	if _, ok := r.Metadata["name"]; !ok {
		return gorm.ErrInvalidData
	}

	// Ensure Spec is not nil (database constraint)
	if r.Spec == nil {
		r.Spec = make(JSONB)
	}

	return nil
}

// BeforeUpdate hook to update metadata timestamp
func (r *Resource) BeforeUpdate(tx *gorm.DB) error {
	if r.Metadata == nil {
		r.Metadata = make(JSONB)
	}

	// Update timestamp in metadata
	r.Metadata["updated_at"] = time.Now().Format(time.RFC3339)

	// Ensure Spec is not nil
	if r.Spec == nil {
		r.Spec = make(JSONB)
	}

	return nil
}

// GetName returns the resource name from metadata
func (r *Resource) GetName() string {
	if r.Metadata == nil {
		return ""
	}
	if name, ok := r.Metadata["name"].(string); ok {
		return name
	}
	return ""
}

// GetOwner returns the resource owner from metadata
func (r *Resource) GetOwner() string {
	if r.Metadata == nil {
		return ""
	}
	if owner, ok := r.Metadata["owner"].(string); ok {
		return owner
	}
	return ""
}

// GetNamespace returns the resource namespace from metadata
func (r *Resource) GetNamespace() string {
	if r.Metadata == nil {
		return "default"
	}
	if ns, ok := r.Metadata["namespace"].(string); ok && ns != "" {
		return ns
	}
	return "default"
}

// GetLabels returns the labels from metadata
func (r *Resource) GetLabels() map[string]string {
	if r.Metadata == nil {
		return nil
	}
	if labels, ok := r.Metadata["labels"].(map[string]interface{}); ok {
		result := make(map[string]string)
		for k, v := range labels {
			if str, ok := v.(string); ok {
				result[k] = str
			}
		}
		return result
	}
	return nil
}

// ResourceList represents a list of resources with pagination
type ResourceList struct {
	Items []Resource `json:"items"`
	Total int64      `json:"total"`
	Page  int        `json:"page"`
	Size  int        `json:"size"`
}
