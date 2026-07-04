package db

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// Phase 3 tests: buildJSONBAccessor for nested spec field queries.

func TestBuildJSONBAccessor(t *testing.T) {
	tests := []struct {
		name   string
		column string
		key    string
		want   string
	}{
		{
			name:   "single key",
			column: "spec",
			key:    "cpu",
			want:   "spec->>'cpu'",
		},
		{
			name:   "two-level nested key",
			column: "spec",
			key:    "pricing.unit_price",
			want:   "spec->'pricing'->>'unit_price'",
		},
		{
			name:   "three-level nested key",
			column: "spec",
			key:    "pricing.tiers.level1",
			want:   "spec->'pricing'->'tiers'->>'level1'",
		},
		{
			name:   "capacity.available",
			column: "spec",
			key:    "capacity.available",
			want:   "spec->'capacity'->>'available'",
		},
		{
			name:   "metadata column",
			column: "metadata",
			key:    "labels.env",
			want:   "metadata->'labels'->>'env'",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := buildJSONBAccessor(tt.column, tt.key)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestGormDB(t *testing.T) {
	db := setupTestDB(t)
	repo := NewResourceRepository(db)

	gormDB := repo.GormDB()
	assert.NotNil(t, gormDB)
	assert.Equal(t, db, gormDB)
}
