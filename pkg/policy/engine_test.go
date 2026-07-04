package policy

import (
	"fmt"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/h2os/onesystem/pkg/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupTestDB(t *testing.T) *gorm.DB {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)

	err = db.AutoMigrate(&models.Resource{})
	require.NoError(t, err)

	return db
}

func TestEngine_EvaluateRoles(t *testing.T) {
	db := setupTestDB(t)
	engine := NewEngine(db)

	// Create AccessBindings
	bindings := []models.AccessBindingSpec{
		{
			Subject:  models.Subject{Kind: "User", Name: "alice"},
			Role:     models.RoleRef{Name: "admin"},
			Resource: models.ResourceTarget{Kind: "Machine", MatchLabels: map[string]string{"env": "prod"}},
		},
		{
			Subject:  models.Subject{Kind: "User", Name: "alice"},
			Role:     models.RoleRef{Name: "viewer"},
			Resource: models.ResourceTarget{Kind: "Machine", MatchLabels: map[string]string{"env": "dev"}},
		},
		{
			Subject:  models.Subject{Kind: "User", Name: "bob"},
			Role:     models.RoleRef{Name: "editor"},
			Resource: models.ResourceTarget{Kind: "Machine", MatchLabels: map[string]string{"env": "prod"}},
		},
	}

	for i, spec := range bindings {
		res, err := models.NewAccessBinding(fmt.Sprintf("binding-%d", i), spec)
		require.NoError(t, err)
		err = db.Create(res).Error
		require.NoError(t, err)
	}

	// Create a non-AccessBinding resource to ensure it's ignored
	otherRes := &models.Resource{
		Kind:     "Machine",
		Metadata: models.JSONB{"name": "vm-1"},
		Spec:     models.JSONB{"ip": "1.2.3.4"},
	}
	require.NoError(t, db.Create(otherRes).Error)

	tests := []struct {
		name          string
		user          string
		expectedRoles []string
	}{
		{
			name:          "alice has multiple roles",
			user:          "alice",
			expectedRoles: []string{"admin", "viewer"},
		},
		{
			name:          "bob has one role",
			user:          "bob",
			expectedRoles: []string{"editor"},
		},
		{
			name:          "charlie has no roles",
			user:          "charlie",
			expectedRoles: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			roles, err := engine.EvaluateRoles(tt.user)
			require.NoError(t, err)
			assert.ElementsMatch(t, tt.expectedRoles, roles)
		})
	}
}
