package db

import (
	"os"
	"testing"

	"github.com/h2os/onesystem/pkg/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// integrationTestConfig returns db config pointing at onesystem_test.
// Skips if DB_PASSWORD env is not set AND no default password resolves.
func integrationTestConfig(t *testing.T) Config {
	t.Helper()
	host := getEnvOrDefault("DB_HOST", "localhost")
	port := 5432
	user := getEnvOrDefault("DB_USER", "onesystem")
	password := getEnvOrDefault("DB_PASSWORD", "onesystem")
	dbname := getEnvOrDefault("DB_NAME_TEST", "onesystem_test")
	cfg := Config{
		Host:     host,
		Port:     port,
		User:     user,
		Password: password,
		DBName:   dbname,
		SSLMode:  "disable",
	}
	// Quick connectivity check
	if err := InitDB(cfg); err != nil {
		t.Skipf("Skipping DB integration test (cannot connect: %v)", err)
	}
	return cfg
}

func getEnvOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// TestInitDB_RealPostgres verifies InitDB connects to the real PostgreSQL instance.
func TestInitDB_RealPostgres(t *testing.T) {
	cfg := integrationTestConfig(t)
	err := InitDB(cfg)
	require.NoError(t, err)
	// Verify connection is usable
	sqlDB, err := DB.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Ping())
}

// TestAutoMigrate_CreatesAllTables verifies that AutoMigrate creates all required tables.
func TestAutoMigrate_CreatesAllTables(t *testing.T) {
	integrationTestConfig(t)
	require.NoError(t, AutoMigrate())

	// Check tables exist via raw SQL
	tables := []string{"resources", "namespaces", "namespace_members"}
	for _, tbl := range tables {
		var count int64
		err := DB.Raw(
			"SELECT COUNT(*) FROM information_schema.tables WHERE table_schema='public' AND table_name=?",
			tbl,
		).Scan(&count).Error
		require.NoError(t, err, "checking table %s", tbl)
		assert.Equal(t, int64(1), count, "table %s should exist after AutoMigrate", tbl)
	}
}

// TestAutoMigrate_GINIndexesCreated verifies that GIN indexes on JSONB columns are present.
func TestAutoMigrate_GINIndexesCreated(t *testing.T) {
	integrationTestConfig(t)
	require.NoError(t, AutoMigrate())

	indexes := []string{
		"idx_resources_metadata_gin",
		"idx_resources_spec_gin",
		"idx_resources_metadata_name",
		"idx_resources_metadata_namespace",
	}
	for _, idx := range indexes {
		var count int64
		err := DB.Raw(
			"SELECT COUNT(*) FROM pg_indexes WHERE schemaname='public' AND indexname=?",
			idx,
		).Scan(&count).Error
		require.NoError(t, err)
		assert.Equal(t, int64(1), count, "index %s should exist", idx)
	}
}

// TestClose_ReturnsNoError verifies Close releases the connection pool cleanly.
func TestClose_ReturnsNoError(t *testing.T) {
	integrationTestConfig(t)
	require.NoError(t, AutoMigrate())
	require.NoError(t, Close())
}

// TestSearchWithSpecOperators_Postgres verifies numeric operator queries work on real PostgreSQL.
func TestSearchWithSpecOperators_Postgres(t *testing.T) {
	integrationTestConfig(t)
	require.NoError(t, AutoMigrate())

	repo := NewResourceRepository(DB)

	// Use a unique kind so tests don't interfere
	kind := "IntegTest_SpecOp"

	// Clean up before and after
	DB.Where("LOWER(kind) = ?", "integtest_specop").Delete(&models.Resource{})
	t.Cleanup(func() {
		DB.Where("LOWER(kind) = ?", "integtest_specop").Delete(&models.Resource{})
	})

	for i := 1; i <= 5; i++ {
		r := &models.Resource{
			APIVersion: "v1",
			Kind:       kind,
			Metadata:   map[string]interface{}{"name": "spec-test-" + string(rune('0'+i))},
			Spec:       map[string]interface{}{"replicas": i, "memory": i * 100},
		}
		require.NoError(t, repo.Create(r))
	}

	tests := []struct {
		name          string
		specFilters   map[string]string
		operators     map[string]string
		expectedCount int64
	}{
		{
			name:          "greater than 3",
			specFilters:   map[string]string{"replicas": "3"},
			operators:     map[string]string{"replicas": ">"},
			expectedCount: 2, // 4, 5
		},
		{
			name:          "less than or equal 2",
			specFilters:   map[string]string{"replicas": "2"},
			operators:     map[string]string{"replicas": "<="},
			expectedCount: 2, // 1, 2
		},
		{
			name:          "equals 3",
			specFilters:   map[string]string{"replicas": "3"},
			operators:     map[string]string{"replicas": "="},
			expectedCount: 1,
		},
		{
			name:          "not equals 1",
			specFilters:   map[string]string{"replicas": "1"},
			operators:     map[string]string{"replicas": "!="},
			expectedCount: 4,
		},
		{
			name: "multi-condition: replicas>=2 AND memory<=300",
			specFilters: map[string]string{
				"replicas": "2",
				"memory":   "300",
			},
			operators: map[string]string{
				"replicas": ">=",
				"memory":   "<=",
			},
			expectedCount: 2, // items 2, 3 (replicas=2,3 AND memory=200,300)
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := repo.SearchWithSpecOperators(kind, map[string]interface{}{}, tt.specFilters, tt.operators, 1, 10)
			require.NoError(t, err)
			assert.Equal(t, tt.expectedCount, result.Total, "case: %s", tt.name)
		})
	}
}

// TestGetByOwner_Postgres verifies GetByOwner returns resources for a specific owner.
func TestGetByOwner_Postgres(t *testing.T) {
	integrationTestConfig(t)
	require.NoError(t, AutoMigrate())

	repo := NewResourceRepository(DB)
	kind := "IntegTest_Owner"

	DB.Where("LOWER(kind) = ?", "integtest_owner").Delete(&models.Resource{})
	t.Cleanup(func() {
		DB.Where("LOWER(kind) = ?", "integtest_owner").Delete(&models.Resource{})
	})

	for i := 1; i <= 3; i++ {
		r := &models.Resource{
			APIVersion: "v1",
			Kind:       kind,
			Metadata:   map[string]interface{}{"name": "owner-test-" + string(rune('0'+i)), "owner": "alice-integ"},
		}
		require.NoError(t, repo.Create(r))
	}
	// one belonging to bob
	r := &models.Resource{
		APIVersion: "v1",
		Kind:       kind,
		Metadata:   map[string]interface{}{"name": "owner-test-bob", "owner": "bob-integ"},
	}
	require.NoError(t, repo.Create(r))

	result, err := repo.GetByOwner("alice-integ", 1, 100)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, result.Total, int64(3))

	result, err = repo.GetByOwner("bob-integ", 1, 100)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, result.Total, int64(1))

	result, err = repo.GetByOwner("nobody-integ", 1, 100)
	require.NoError(t, err)
	assert.Equal(t, int64(0), result.Total)
}
