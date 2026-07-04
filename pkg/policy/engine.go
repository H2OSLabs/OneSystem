package policy

import (
	"fmt"

	"github.com/h2os/onesystem/pkg/models"
	"gorm.io/gorm"
)

// Engine is the Policy Enforcement Point (PEP).
// It evaluates AccessBindings to determine user permissions.
type Engine struct {
	db *gorm.DB
}

// NewEngine creates a new Policy Engine.
func NewEngine(db *gorm.DB) *Engine {
	return &Engine{db: db}
}

// EvaluateRoles returns the distinct Teleport Role names the given user is entitled to,
// based on AccessBinding resources stored in the system.
//
// IMPORTANT: userUUID MUST be the OneAuth UUID (OIDC sub claim) — the same value stored
// in AccessBindingSpec.Subject.Name when the binding was created.
// Passing a username, email, or phone number will silently return an empty role list
// because no bindings will match.
func (e *Engine) EvaluateRoles(userUUID string) ([]string, error) {
	var bindings []models.Resource

	// Query for AccessBinding resources
	query := e.db.Model(&models.Resource{}).Where("kind = ?", "AccessBinding")

	// Optimized query for Postgres
	if e.db.Dialector.Name() == "postgres" {
		query = query.Where("spec -> 'subject' ->> 'name' = ?", userUUID)
	}

	err := query.Find(&bindings).Error
	if err != nil {
		return nil, fmt.Errorf("failed to query access bindings: %w", err)
	}

	// Use a map to deduplicate roles
	roleSet := make(map[string]struct{})
	for _, r := range bindings {
		binding, err := models.ParseAccessBinding(&r)
		if err != nil {
			continue
		}

		// Manual filter for SQLite (tests)
		if e.db.Dialector.Name() != "postgres" {
			if binding.Spec.Subject.Name != userUUID {
				continue
			}
		}

		if binding.Spec.Role.Name != "" {
			roleSet[binding.Spec.Role.Name] = struct{}{}
		}
	}

	var result []string
	for role := range roleSet {
		result = append(result, role)
	}

	return result, nil
}
