package db

import (
	"errors"

	"github.com/h2os/onesystem/pkg/models"
	"gorm.io/gorm"
)

// NamespaceRepository handles namespace membership queries
type NamespaceRepository struct {
	db *gorm.DB
}

// NewNamespaceRepository creates a new NamespaceRepository
func NewNamespaceRepository(db *gorm.DB) *NamespaceRepository {
	return &NamespaceRepository{db: db}
}

// GetMemberRole returns the user's role in the namespace, or "" if not a member.
func (r *NamespaceRepository) GetMemberRole(userID, namespace string) (string, error) {
	var member models.NamespaceMember
	err := r.db.Where("namespace = ? AND user_id = ?", namespace, userID).First(&member).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", nil
		}
		return "", err
	}
	return member.Role, nil
}

// IsMember returns true if the user is a member of the namespace (any role).
func (r *NamespaceRepository) IsMember(userID, namespace string) (bool, error) {
	role, err := r.GetMemberRole(userID, namespace)
	return role != "", err
}

// CanWrite returns true if the user can create/update resources in the namespace.
// Requires editor or admin role.
func (r *NamespaceRepository) CanWrite(userID, namespace string) (bool, error) {
	role, err := r.GetMemberRole(userID, namespace)
	if err != nil {
		return false, err
	}
	return role == models.NamespaceRoleEditor || role == models.NamespaceRoleAdmin, nil
}

// CanDelete returns true if the user can delete resources in the namespace.
// Requires admin role.
func (r *NamespaceRepository) CanDelete(userID, namespace string) (bool, error) {
	role, err := r.GetMemberRole(userID, namespace)
	if err != nil {
		return false, err
	}
	return role == models.NamespaceRoleAdmin, nil
}

// ListUserNamespaces returns all namespace names where the user is a member (any role).
func (r *NamespaceRepository) ListUserNamespaces(userID string) ([]string, error) {
	var namespaces []string
	err := r.db.Model(&models.NamespaceMember{}).
		Where("user_id = ?", userID).
		Pluck("namespace", &namespaces).Error
	return namespaces, err
}

// ListNamespaceMembers returns all members of a namespace.
func (r *NamespaceRepository) ListNamespaceMembers(namespace string) ([]models.NamespaceMember, error) {
	var members []models.NamespaceMember
	err := r.db.Where("namespace = ?", namespace).Find(&members).Error
	return members, err
}

// IsPersonalNamespace returns true if the namespace is the user's personal namespace.
func IsPersonalNamespace(namespace, userID string) bool {
	return namespace == "user-"+userID || namespace == "default"
}
