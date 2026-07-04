package oneql

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Phase 3 tests: nested spec fields for ResPool v2 queries.

func TestParser_NestedSpecFields(t *testing.T) {
	parser := NewParser()

	t.Run("single nested spec field", func(t *testing.T) {
		q, err := parser.Parse("spec.pricing.unit_price<=10")
		require.NoError(t, err)
		assert.Equal(t, "10", q.SpecFilters["pricing.unit_price"])
		assert.Equal(t, OpLessThanOrEqual, q.Operators["pricing.unit_price"])
	})

	t.Run("multiple nested spec fields", func(t *testing.T) {
		q, err := parser.Parse("spec.pricing.unit_price<=10 spec.capacity.available>=4")
		require.NoError(t, err)
		assert.Equal(t, "10", q.SpecFilters["pricing.unit_price"])
		assert.Equal(t, OpLessThanOrEqual, q.Operators["pricing.unit_price"])
		assert.Equal(t, "4", q.SpecFilters["capacity.available"])
		assert.Equal(t, OpGreaterThanOrEqual, q.Operators["capacity.available"])
	})

	t.Run("nested spec with colon (equal)", func(t *testing.T) {
		q, err := parser.Parse("spec.pricing.model:per_unit")
		require.NoError(t, err)
		assert.Equal(t, "per_unit", q.SpecFilters["pricing.model"])
		assert.Equal(t, OpEqual, q.Operators["pricing.model"])
	})

	t.Run("mixed label and nested spec", func(t *testing.T) {
		q, err := parser.Parse("label.respool.consumer:alice spec.pricing.currency:USDT")
		require.NoError(t, err)
		assert.Equal(t, "alice", q.Labels["respool.consumer"])
		assert.Equal(t, "USDT", q.SpecFilters["pricing.currency"])
	})

	t.Run("respool label filters", func(t *testing.T) {
		q, err := parser.Parse("label.respool.phase:active label.respool.consumer:bob")
		require.NoError(t, err)
		assert.Equal(t, "active", q.Labels["respool.phase"])
		assert.Equal(t, "bob", q.Labels["respool.consumer"])
	})

	t.Run("spec lease end comparison", func(t *testing.T) {
		q, err := parser.Parse("spec.lease.end<=2026-03-06T11:00:00Z")
		require.NoError(t, err)
		// The <= operator is detected before ":", so the full value is preserved.
		assert.Equal(t, "2026-03-06T11:00:00Z", q.SpecFilters["lease.end"])
		assert.Equal(t, OpLessThanOrEqual, q.Operators["lease.end"])
	})

	t.Run("HasSpecFilters", func(t *testing.T) {
		q, err := parser.Parse("spec.pricing.unit_price<=10")
		require.NoError(t, err)
		assert.True(t, q.HasSpecFilters())

		q2, err := parser.Parse("label.env:prod")
		require.NoError(t, err)
		assert.False(t, q2.HasSpecFilters())
	})

	t.Run("GetSpecFilter", func(t *testing.T) {
		q, err := parser.Parse("spec.capacity.available>=4")
		require.NoError(t, err)

		val, op, ok := q.GetSpecFilter("capacity.available")
		assert.True(t, ok)
		assert.Equal(t, "4", val)
		assert.Equal(t, OpGreaterThanOrEqual, op)

		_, _, ok = q.GetSpecFilter("nonexistent")
		assert.False(t, ok)
	})

	t.Run("ToRepositoryFilters includes labels", func(t *testing.T) {
		q, err := parser.Parse("label.respool.phase:active owner:admin")
		require.NoError(t, err)

		filters := q.ToRepositoryFilters()
		assert.Equal(t, "active", filters["respool.phase"])
		assert.Equal(t, "admin", filters["owner"])
	})
}

func TestParser_Sort(t *testing.T) {
	parser := NewParser()

	t.Run("single sort field ascending", func(t *testing.T) {
		q, err := parser.Parse("owner:admin --sort name:asc")
		require.NoError(t, err)
		assert.Equal(t, "admin", q.Filters["owner"])
		require.Len(t, q.Sort, 1)
		assert.Equal(t, "name", q.Sort[0].Field)
		assert.False(t, q.Sort[0].Desc)
	})

	t.Run("single sort field descending", func(t *testing.T) {
		q, err := parser.Parse("--sort created_at:desc")
		require.NoError(t, err)
		require.Len(t, q.Sort, 1)
		assert.Equal(t, "created_at", q.Sort[0].Field)
		assert.True(t, q.Sort[0].Desc)
	})

	t.Run("multiple sort fields", func(t *testing.T) {
		q, err := parser.Parse("--sort name:asc,spec.pricing.unit_price:desc")
		require.NoError(t, err)
		require.Len(t, q.Sort, 2)
		assert.Equal(t, "name", q.Sort[0].Field)
		assert.False(t, q.Sort[0].Desc)
		assert.Equal(t, "spec.pricing.unit_price", q.Sort[1].Field)
		assert.True(t, q.Sort[1].Desc)
	})

	t.Run("sort field without direction defaults to asc", func(t *testing.T) {
		q, err := parser.Parse("--sort name")
		require.NoError(t, err)
		require.Len(t, q.Sort, 1)
		assert.Equal(t, "name", q.Sort[0].Field)
		assert.False(t, q.Sort[0].Desc)
	})

	t.Run("sort combined with spec filters", func(t *testing.T) {
		q, err := parser.Parse("spec.pricing.unit_price<=10 --sort spec.pricing.unit_price:asc")
		require.NoError(t, err)
		assert.Equal(t, "10", q.SpecFilters["pricing.unit_price"])
		require.Len(t, q.Sort, 1)
		assert.Equal(t, "spec.pricing.unit_price", q.Sort[0].Field)
	})

	t.Run("no sort returns nil", func(t *testing.T) {
		q, err := parser.Parse("owner:admin")
		require.NoError(t, err)
		assert.Nil(t, q.Sort)
	})

	t.Run("ToOrderClauses metadata field", func(t *testing.T) {
		q, err := parser.Parse("--sort name:asc")
		require.NoError(t, err)
		clauses := q.ToOrderClauses()
		require.Len(t, clauses, 1)
		assert.Equal(t, "metadata->>'name' ASC", clauses[0])
	})

	t.Run("ToOrderClauses spec field", func(t *testing.T) {
		q, err := parser.Parse("--sort spec.pricing.unit_price:desc")
		require.NoError(t, err)
		clauses := q.ToOrderClauses()
		require.Len(t, clauses, 1)
		assert.Equal(t, "spec->'pricing'->>'unit_price' DESC", clauses[0])
	})

	t.Run("ToOrderClauses kind field", func(t *testing.T) {
		q, err := parser.Parse("--sort kind:asc")
		require.NoError(t, err)
		clauses := q.ToOrderClauses()
		assert.Equal(t, "kind ASC", clauses[0])
	})

	t.Run("ToOrderClauses no sort returns nil", func(t *testing.T) {
		q, err := parser.Parse("owner:admin")
		require.NoError(t, err)
		assert.Nil(t, q.ToOrderClauses())
	})

	t.Run("String includes sort", func(t *testing.T) {
		q, err := parser.Parse("--sort name:asc,kind:desc")
		require.NoError(t, err)
		s := q.String()
		assert.Contains(t, s, "--sort name:asc,kind:desc")
	})
}
