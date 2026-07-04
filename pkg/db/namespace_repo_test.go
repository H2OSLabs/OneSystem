package db

import (
	"testing"

	glebsqlite "github.com/glebarez/sqlite"
	"github.com/h2os/onesystem/pkg/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupNamespaceTestDB(t *testing.T) *gorm.DB {
	// Use pure-Go SQLite (no CGO required) so tests run without CGO_ENABLED=1
	db, err := gorm.Open(glebsqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	err = db.AutoMigrate(&models.NamespaceMember{})
	require.NoError(t, err)
	return db
}

func seedMember(t *testing.T, db *gorm.DB, namespace, userID, role string) {
	t.Helper()
	err := db.Create(&models.NamespaceMember{
		Namespace: namespace,
		UserID:    userID,
		Role:      role,
	}).Error
	require.NoError(t, err)
}

// ─── GetMemberRole ──────────────────────────────────────────────────────────

func TestGetMemberRole_ReturnsMemberRole(t *testing.T) {
	db := setupNamespaceTestDB(t)
	repo := NewNamespaceRepository(db)
	seedMember(t, db, "team-a", "alice", models.NamespaceRoleEditor)

	role, err := repo.GetMemberRole("alice", "team-a")
	require.NoError(t, err)
	assert.Equal(t, models.NamespaceRoleEditor, role)
}

func TestGetMemberRole_ReturnsEmptyForNonMember(t *testing.T) {
	db := setupNamespaceTestDB(t)
	repo := NewNamespaceRepository(db)
	seedMember(t, db, "team-a", "alice", models.NamespaceRoleEditor)

	role, err := repo.GetMemberRole("bob", "team-a")
	require.NoError(t, err)
	assert.Equal(t, "", role)
}

func TestGetMemberRole_ReturnsEmptyForUnknownNamespace(t *testing.T) {
	db := setupNamespaceTestDB(t)
	repo := NewNamespaceRepository(db)

	role, err := repo.GetMemberRole("alice", "nonexistent")
	require.NoError(t, err)
	assert.Equal(t, "", role)
}

func TestGetMemberRole_AllRoleVariants(t *testing.T) {
	db := setupNamespaceTestDB(t)
	repo := NewNamespaceRepository(db)

	roles := []string{
		models.NamespaceRoleViewer,
		models.NamespaceRoleEditor,
		models.NamespaceRoleAdmin,
	}
	for _, r := range roles {
		seedMember(t, db, "ns-"+r, "user-"+r, r)
		got, err := repo.GetMemberRole("user-"+r, "ns-"+r)
		require.NoError(t, err)
		assert.Equal(t, r, got, "role mismatch for %s", r)
	}
}

// ─── IsMember ────────────────────────────────────────────────────────────────

func TestIsMember_TrueForMember(t *testing.T) {
	db := setupNamespaceTestDB(t)
	repo := NewNamespaceRepository(db)
	seedMember(t, db, "team-b", "carol", models.NamespaceRoleViewer)

	ok, err := repo.IsMember("carol", "team-b")
	require.NoError(t, err)
	assert.True(t, ok)
}

func TestIsMember_FalseForNonMember(t *testing.T) {
	db := setupNamespaceTestDB(t)
	repo := NewNamespaceRepository(db)
	seedMember(t, db, "team-b", "carol", models.NamespaceRoleViewer)

	ok, err := repo.IsMember("dave", "team-b")
	require.NoError(t, err)
	assert.False(t, ok)
}

// ─── CanWrite ────────────────────────────────────────────────────────────────

func TestCanWrite_EditorCanWrite(t *testing.T) {
	db := setupNamespaceTestDB(t)
	repo := NewNamespaceRepository(db)
	seedMember(t, db, "shared", "editor-user", models.NamespaceRoleEditor)

	ok, err := repo.CanWrite("editor-user", "shared")
	require.NoError(t, err)
	assert.True(t, ok)
}

func TestCanWrite_AdminCanWrite(t *testing.T) {
	db := setupNamespaceTestDB(t)
	repo := NewNamespaceRepository(db)
	seedMember(t, db, "shared", "admin-user", models.NamespaceRoleAdmin)

	ok, err := repo.CanWrite("admin-user", "shared")
	require.NoError(t, err)
	assert.True(t, ok)
}

func TestCanWrite_ViewerCannotWrite(t *testing.T) {
	db := setupNamespaceTestDB(t)
	repo := NewNamespaceRepository(db)
	seedMember(t, db, "shared", "viewer-user", models.NamespaceRoleViewer)

	ok, err := repo.CanWrite("viewer-user", "shared")
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestCanWrite_NonMemberCannotWrite(t *testing.T) {
	db := setupNamespaceTestDB(t)
	repo := NewNamespaceRepository(db)

	ok, err := repo.CanWrite("nobody", "shared")
	require.NoError(t, err)
	assert.False(t, ok)
}

// ─── CanDelete ───────────────────────────────────────────────────────────────

func TestCanDelete_AdminCanDelete(t *testing.T) {
	db := setupNamespaceTestDB(t)
	repo := NewNamespaceRepository(db)
	seedMember(t, db, "ops", "admin-user", models.NamespaceRoleAdmin)

	ok, err := repo.CanDelete("admin-user", "ops")
	require.NoError(t, err)
	assert.True(t, ok)
}

func TestCanDelete_EditorCannotDelete(t *testing.T) {
	db := setupNamespaceTestDB(t)
	repo := NewNamespaceRepository(db)
	seedMember(t, db, "ops", "editor-user", models.NamespaceRoleEditor)

	ok, err := repo.CanDelete("editor-user", "ops")
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestCanDelete_ViewerCannotDelete(t *testing.T) {
	db := setupNamespaceTestDB(t)
	repo := NewNamespaceRepository(db)
	seedMember(t, db, "ops", "viewer-user", models.NamespaceRoleViewer)

	ok, err := repo.CanDelete("viewer-user", "ops")
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestCanDelete_NonMemberCannotDelete(t *testing.T) {
	db := setupNamespaceTestDB(t)
	repo := NewNamespaceRepository(db)

	ok, err := repo.CanDelete("nobody", "ops")
	require.NoError(t, err)
	assert.False(t, ok)
}

// ─── IsPersonalNamespace ─────────────────────────────────────────────────────

func TestIsPersonalNamespace(t *testing.T) {
	tests := []struct {
		namespace string
		username  string
		expected  bool
	}{
		{"user-alice", "alice", true},
		{"user-bob", "bob", true},
		{"default", "alice", true},
		{"default", "bob", true},
		{"team-x", "alice", false},
		{"user-alice", "bob", false},  // mismatch
		{"user-", "", true},            // "user-"+"" == "user-" → personal
		{"production", "alice", false},
	}

	for _, tt := range tests {
		t.Run(tt.namespace+"_"+tt.username, func(t *testing.T) {
			assert.Equal(t, tt.expected, IsPersonalNamespace(tt.namespace, tt.username))
		})
	}
}

// ─── ListUserNamespaces ──────────────────────────────────────────────────────

func TestListUserNamespaces_ReturnsMemberNamespaces(t *testing.T) {
	db := setupNamespaceTestDB(t)
	repo := NewNamespaceRepository(db)
	seedMember(t, db, "team-a", "alice", models.NamespaceRoleEditor)
	seedMember(t, db, "team-b", "alice", models.NamespaceRoleViewer)
	seedMember(t, db, "team-c", "bob", models.NamespaceRoleAdmin)

	ns, err := repo.ListUserNamespaces("alice")
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"team-a", "team-b"}, ns)
}

func TestListUserNamespaces_EmptyForNonMember(t *testing.T) {
	db := setupNamespaceTestDB(t)
	repo := NewNamespaceRepository(db)
	seedMember(t, db, "team-a", "alice", models.NamespaceRoleEditor)

	ns, err := repo.ListUserNamespaces("nobody")
	require.NoError(t, err)
	assert.Empty(t, ns)
}

// ─── NewNamespaceRepository ───────────────────────────────────────────────────

func TestNewNamespaceRepository_NotNil(t *testing.T) {
	db := setupNamespaceTestDB(t)
	repo := NewNamespaceRepository(db)
	assert.NotNil(t, repo)
}
