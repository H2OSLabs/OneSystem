package models

import "time"

// Namespace represents a logical space for resource isolation
type Namespace struct {
	Name      string            `gorm:"type:varchar(100);primaryKey" json:"name"`
	Owner     string            `gorm:"type:varchar(255);not null;index" json:"owner"`
	CreatedAt time.Time         `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt time.Time         `gorm:"autoUpdateTime" json:"updated_at"`
	Members   []NamespaceMember `gorm:"foreignKey:Namespace;references:Name" json:"members,omitempty"`
}

// TableName overrides the default table name
func (Namespace) TableName() string {
	return "namespaces"
}

// NamespaceMember represents a user's membership and role in a namespace
type NamespaceMember struct {
	Namespace string    `gorm:"type:varchar(100);primaryKey" json:"namespace"`
	UserID    string    `gorm:"type:varchar(255);primaryKey" json:"user_id"`
	Role      string    `gorm:"type:varchar(50);not null;default:'viewer'" json:"role"` // viewer, editor, admin
	CreatedAt time.Time `gorm:"autoCreateTime" json:"created_at"`
}

// TableName overrides the default table name
func (NamespaceMember) TableName() string {
	return "namespace_members"
}

// NamespaceRole constants
const (
	NamespaceRoleViewer = "viewer"
	NamespaceRoleEditor = "editor"
	NamespaceRoleAdmin  = "admin"
)

// CanWrite checks if the role allows write operations
func (m *NamespaceMember) CanWrite() bool {
	return m.Role == NamespaceRoleEditor || m.Role == NamespaceRoleAdmin
}

// CanDelete checks if the role allows delete operations
func (m *NamespaceMember) CanDelete() bool {
	return m.Role == NamespaceRoleAdmin
}

// CanManageMembers checks if the role allows member management
func (m *NamespaceMember) CanManageMembers() bool {
	return m.Role == NamespaceRoleAdmin
}
