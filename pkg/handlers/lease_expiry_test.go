package handlers

import (
	"context"
	"testing"
	"time"

	"github.com/h2os/onesystem/pkg/db"
	"github.com/h2os/onesystem/pkg/eventbus"
	"github.com/h2os/onesystem/pkg/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLeaseExpiryChecker_FindExpired(t *testing.T) {
	testDB := setupTestDB(t)
	repo := db.NewResourceRepository(testDB)
	bus := eventbus.NewMemoryBus()
	defer bus.Close()

	checker := NewLeaseExpiryChecker(repo, bus, time.Minute)

	now := time.Now().UTC()
	past := now.Add(-1 * time.Hour).Format(time.RFC3339)
	future := now.Add(1 * time.Hour).Format(time.RFC3339)

	// Active allocation with expired lease.
	expired := &models.Resource{
		APIVersion: "v1",
		Kind:       "Allocation",
		Metadata: models.JSONB{
			"name":      "alloc-expired",
			"namespace": "team-ops",
			"owner":     "uid-admin",
			"labels":    map[string]interface{}{"respool.phase": "active"},
		},
		Spec: models.JSONB{
			"resource_ref": map[string]interface{}{"kind": "BareMetalServer", "name": "gpu-x", "namespace": "team-ops"},
			"amount":       map[string]interface{}{"value": 2.0, "unit": "A100-hour"},
			"pricing":      map[string]interface{}{"model": "per_unit", "unit_price": 5.0, "currency": "USDT"},
			"lease":        map[string]interface{}{"start": past, "end": past},
		},
		Status: models.JSONB{"phase": "active", "usage_reported": 2.0},
	}
	require.NoError(t, testDB.Create(expired).Error)

	// Active allocation with future lease (should NOT be found).
	notExpired := &models.Resource{
		APIVersion: "v1",
		Kind:       "Allocation",
		Metadata: models.JSONB{
			"name":      "alloc-future",
			"namespace": "team-ops",
			"owner":     "uid-admin",
			"labels":    map[string]interface{}{"respool.phase": "active"},
		},
		Spec: models.JSONB{
			"resource_ref": map[string]interface{}{"kind": "BareMetalServer", "name": "gpu-y", "namespace": "team-ops"},
			"amount":       map[string]interface{}{"value": 1.0, "unit": "A100-hour"},
			"pricing":      map[string]interface{}{"model": "fixed", "unit_price": 10.0, "currency": "USDT"},
			"lease":        map[string]interface{}{"start": past, "end": future},
		},
		Status: models.JSONB{"phase": "active"},
	}
	require.NoError(t, testDB.Create(notExpired).Error)

	// Active allocation without lease.end (should NOT be found).
	noEnd := &models.Resource{
		APIVersion: "v1",
		Kind:       "Allocation",
		Metadata: models.JSONB{
			"name":      "alloc-no-end",
			"namespace": "team-ops",
			"owner":     "uid-admin",
			"labels":    map[string]interface{}{"respool.phase": "active"},
		},
		Spec: models.JSONB{
			"resource_ref": map[string]interface{}{"kind": "BareMetalServer", "name": "gpu-z", "namespace": "team-ops"},
			"amount":       map[string]interface{}{"value": 1.0, "unit": "A100-hour"},
			"pricing":      map[string]interface{}{"model": "fixed", "unit_price": 10.0, "currency": "USDT"},
			"lease":        map[string]interface{}{"start": past},
		},
		Status: models.JSONB{"phase": "active"},
	}
	require.NoError(t, testDB.Create(noEnd).Error)

	// Released allocation with past lease (should NOT be found — already released).
	released := &models.Resource{
		APIVersion: "v1",
		Kind:       "Allocation",
		Metadata: models.JSONB{
			"name":      "alloc-released",
			"namespace": "team-ops",
			"owner":     "uid-admin",
			"labels":    map[string]interface{}{"respool.phase": "released"},
		},
		Spec: models.JSONB{
			"resource_ref": map[string]interface{}{"kind": "BareMetalServer", "name": "gpu-z", "namespace": "team-ops"},
			"amount":       map[string]interface{}{"value": 1.0, "unit": "A100-hour"},
			"pricing":      map[string]interface{}{"model": "fixed", "unit_price": 10.0, "currency": "USDT"},
			"lease":        map[string]interface{}{"start": past, "end": past},
		},
		Status: models.JSONB{"phase": "released"},
	}
	require.NoError(t, testDB.Create(released).Error)

	// Find expired.
	results, err := checker.findExpiredAllocations(now)
	require.NoError(t, err)
	require.Len(t, results, 1)
	assert.Equal(t, "alloc-expired", results[0].Metadata["name"])
}

func TestLeaseExpiryChecker_ReleaseAllocation(t *testing.T) {
	testDB := setupTestDB(t)
	repo := db.NewResourceRepository(testDB)
	bus := eventbus.NewMemoryBus()
	defer bus.Close()

	checker := NewLeaseExpiryChecker(repo, bus, time.Minute)

	now := time.Now().UTC()
	past := now.Add(-1 * time.Hour).Format(time.RFC3339)

	// Create BMS with capacity.
	bms := &models.Resource{
		APIVersion: "v1",
		Kind:       "BareMetalServer",
		Metadata: models.JSONB{
			"name":      "gpu-lease",
			"namespace": "team-ops",
			"owner":     "uid-admin",
		},
		Spec: models.JSONB{
			"capacity": map[string]interface{}{
				"total":     8.0,
				"available": 4.0, // 4 already allocated
				"unit":      "A100",
			},
		},
	}
	require.NoError(t, testDB.Create(bms).Error)

	// Create active allocation referencing the BMS.
	alloc := &models.Resource{
		APIVersion: "v1",
		Kind:       "Allocation",
		Metadata: models.JSONB{
			"name":      "alloc-lease-test",
			"namespace": "team-ops",
			"owner":     "uid-admin",
			"labels":    map[string]interface{}{"respool.phase": "active", "respool.consumer": "alice"},
		},
		Spec: models.JSONB{
			"resource_ref": map[string]interface{}{"kind": "BareMetalServer", "name": "gpu-lease", "namespace": "team-ops"},
			"amount":       map[string]interface{}{"value": 4.0, "unit": "A100-hour"},
			"pricing":      map[string]interface{}{"model": "per_unit", "unit_price": 5.0, "currency": "USDT"},
			"lease":        map[string]interface{}{"start": past, "end": past},
		},
		Status: models.JSONB{"phase": "active", "usage_reported": 3.0},
	}
	require.NoError(t, testDB.Create(alloc).Error)

	// Release the allocation.
	err := checker.releaseAllocation(context.Background(), alloc, now)
	require.NoError(t, err)

	// Verify allocation is now released.
	assert.Equal(t, models.PhaseReleased, alloc.Status["phase"])
	assert.Equal(t, "lease_expired", alloc.Status["release_reason"])
	assert.Equal(t, 15.0, alloc.Status["invoice_amount"]) // 3.0 × 5.0

	// Verify capacity restored on BMS.
	var updatedBMS models.Resource
	require.NoError(t, testDB.First(&updatedBMS, "id = ?", bms.ID).Error)
	capacity := updatedBMS.Spec["capacity"].(map[string]interface{})
	assert.Equal(t, 8.0, capacity["available"])

	// Verify label updated.
	labels := alloc.Metadata["labels"].(map[string]interface{})
	assert.Equal(t, models.PhaseReleased, labels["respool.phase"])
}

func TestLeaseExpiryChecker_CheckIntegration(t *testing.T) {
	testDB := setupTestDB(t)
	repo := db.NewResourceRepository(testDB)
	bus := eventbus.NewMemoryBus()
	defer bus.Close()

	checker := NewLeaseExpiryChecker(repo, bus, time.Minute)

	now := time.Now().UTC()
	past := now.Add(-1 * time.Hour).Format(time.RFC3339)

	// Create BMS.
	bms := &models.Resource{
		APIVersion: "v1",
		Kind:       "BareMetalServer",
		Metadata:   models.JSONB{"name": "gpu-check", "namespace": "team-ops", "owner": "uid-admin"},
		Spec: models.JSONB{
			"capacity": map[string]interface{}{"total": 10.0, "available": 6.0, "unit": "A100"},
		},
	}
	require.NoError(t, testDB.Create(bms).Error)

	// Create expired allocation.
	alloc := &models.Resource{
		APIVersion: "v1",
		Kind:       "Allocation",
		Metadata: models.JSONB{
			"name": "alloc-check", "namespace": "team-ops", "owner": "uid-admin",
			"labels": map[string]interface{}{"respool.phase": "active"},
		},
		Spec: models.JSONB{
			"resource_ref": map[string]interface{}{"kind": "BareMetalServer", "name": "gpu-check", "namespace": "team-ops"},
			"amount":       map[string]interface{}{"value": 4.0, "unit": "A100-hour"},
			"pricing":      map[string]interface{}{"model": "fixed", "unit_price": 100.0, "currency": "USDT"},
			"lease":        map[string]interface{}{"start": past, "end": past},
		},
		Status: models.JSONB{"phase": "active"},
	}
	require.NoError(t, testDB.Create(alloc).Error)

	// Run check.
	checker.check(context.Background())

	// Verify the allocation was auto-released.
	var updated models.Resource
	require.NoError(t, testDB.First(&updated, "id = ?", alloc.ID).Error)
	assert.Equal(t, models.PhaseReleased, updated.Status["phase"])
	assert.Equal(t, "lease_expired", updated.Status["release_reason"])
	assert.Equal(t, 100.0, updated.Status["invoice_amount"]) // fixed model

	// Verify capacity restored.
	var updatedBMS models.Resource
	require.NoError(t, testDB.First(&updatedBMS, "id = ?", bms.ID).Error)
	cap := updatedBMS.Spec["capacity"].(map[string]interface{})
	assert.Equal(t, 10.0, cap["available"])
}
