package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/h2os/onesystem/pkg/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------- Allocation spec validation ----------

func TestValidateAllocationSpec(t *testing.T) {
	now := time.Now().UTC()

	validSpec := models.JSONB{
		"resource_ref": map[string]interface{}{
			"kind":      "BareMetalServer",
			"name":      "gpu-01",
			"namespace": "team-ops",
		},
		"amount": map[string]interface{}{
			"value": 4.0,
			"unit":  "A100-hour",
		},
		"pricing": map[string]interface{}{
			"model":      "per_unit",
			"unit_price": 8.0,
			"currency":   "USDT",
		},
		"lease": map[string]interface{}{
			"start": now.Format(time.RFC3339),
		},
	}

	t.Run("valid spec passes", func(t *testing.T) {
		err := validateAllocationSpec(validSpec)
		assert.NoError(t, err)
	})

	t.Run("missing resource_ref", func(t *testing.T) {
		spec := models.JSONB{
			"amount":  validSpec["amount"],
			"pricing": validSpec["pricing"],
			"lease":   validSpec["lease"],
		}
		err := validateAllocationSpec(spec)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "resource_ref")
	})

	t.Run("missing resource_ref.kind", func(t *testing.T) {
		spec := models.JSONB{
			"resource_ref": map[string]interface{}{
				"name":      "gpu-01",
				"namespace": "team-ops",
			},
			"amount":  validSpec["amount"],
			"pricing": validSpec["pricing"],
			"lease":   validSpec["lease"],
		}
		err := validateAllocationSpec(spec)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "resource_ref.kind")
	})

	t.Run("missing amount", func(t *testing.T) {
		spec := models.JSONB{
			"resource_ref": validSpec["resource_ref"],
			"pricing":      validSpec["pricing"],
			"lease":        validSpec["lease"],
		}
		err := validateAllocationSpec(spec)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "amount")
	})

	t.Run("zero amount value", func(t *testing.T) {
		spec := models.JSONB{
			"resource_ref": validSpec["resource_ref"],
			"amount": map[string]interface{}{
				"value": 0.0,
				"unit":  "A100-hour",
			},
			"pricing": validSpec["pricing"],
			"lease":   validSpec["lease"],
		}
		err := validateAllocationSpec(spec)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "amount.value")
	})

	t.Run("missing amount unit", func(t *testing.T) {
		spec := models.JSONB{
			"resource_ref": validSpec["resource_ref"],
			"amount": map[string]interface{}{
				"value": 4.0,
			},
			"pricing": validSpec["pricing"],
			"lease":   validSpec["lease"],
		}
		err := validateAllocationSpec(spec)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "amount.unit")
	})

	t.Run("missing pricing", func(t *testing.T) {
		spec := models.JSONB{
			"resource_ref": validSpec["resource_ref"],
			"amount":       validSpec["amount"],
			"lease":        validSpec["lease"],
		}
		err := validateAllocationSpec(spec)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "pricing")
	})

	t.Run("missing pricing model", func(t *testing.T) {
		spec := models.JSONB{
			"resource_ref": validSpec["resource_ref"],
			"amount":       validSpec["amount"],
			"pricing": map[string]interface{}{
				"unit_price": 8.0,
				"currency":   "USDT",
			},
			"lease": validSpec["lease"],
		}
		err := validateAllocationSpec(spec)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "pricing.model")
	})

	t.Run("negative unit_price", func(t *testing.T) {
		spec := models.JSONB{
			"resource_ref": validSpec["resource_ref"],
			"amount":       validSpec["amount"],
			"pricing": map[string]interface{}{
				"model":      "per_unit",
				"unit_price": -1.0,
				"currency":   "USDT",
			},
			"lease": validSpec["lease"],
		}
		err := validateAllocationSpec(spec)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "unit_price")
	})

	t.Run("missing lease", func(t *testing.T) {
		spec := models.JSONB{
			"resource_ref": validSpec["resource_ref"],
			"amount":       validSpec["amount"],
			"pricing":      validSpec["pricing"],
		}
		err := validateAllocationSpec(spec)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "lease")
	})

	t.Run("lease start too old", func(t *testing.T) {
		spec := models.JSONB{
			"resource_ref": validSpec["resource_ref"],
			"amount":       validSpec["amount"],
			"pricing":      validSpec["pricing"],
			"lease": map[string]interface{}{
				"start": now.Add(-10 * time.Minute).Format(time.RFC3339),
			},
		}
		err := validateAllocationSpec(spec)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "5 minutes")
	})

	t.Run("lease end before start", func(t *testing.T) {
		spec := models.JSONB{
			"resource_ref": validSpec["resource_ref"],
			"amount":       validSpec["amount"],
			"pricing":      validSpec["pricing"],
			"lease": map[string]interface{}{
				"start": now.Format(time.RFC3339),
				"end":   now.Add(-1 * time.Hour).Format(time.RFC3339),
			},
		}
		err := validateAllocationSpec(spec)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "end must be after")
	})

	t.Run("valid spec with lease end", func(t *testing.T) {
		spec := models.JSONB{
			"resource_ref": validSpec["resource_ref"],
			"amount":       validSpec["amount"],
			"pricing":      validSpec["pricing"],
			"lease": map[string]interface{}{
				"start": now.Format(time.RFC3339),
				"end":   now.Add(2 * time.Hour).Format(time.RFC3339),
			},
		}
		err := validateAllocationSpec(spec)
		assert.NoError(t, err)
	})
}

// ---------- Invoice calculation ----------

func TestCalculateAndSetInvoice(t *testing.T) {
	t.Run("per_unit model", func(t *testing.T) {
		alloc := &models.Resource{
			Spec: models.JSONB{
				"pricing": map[string]interface{}{
					"model":      "per_unit",
					"unit_price": 8.0,
					"currency":   "USDT",
				},
			},
			Status: models.JSONB{
				"usage_reported": 3.0,
			},
		}
		calculateAndSetInvoice(alloc)
		assert.Equal(t, 24.0, alloc.Status["invoice_amount"])
		assert.Equal(t, "USDT", alloc.Status["invoice_currency"])
	})

	t.Run("fixed model", func(t *testing.T) {
		alloc := &models.Resource{
			Spec: models.JSONB{
				"pricing": map[string]interface{}{
					"model":      "fixed",
					"unit_price": 100.0,
					"currency":   "CNY",
				},
			},
			Status: models.JSONB{
				"usage_reported": 50.0,
			},
		}
		calculateAndSetInvoice(alloc)
		assert.Equal(t, 100.0, alloc.Status["invoice_amount"])
		assert.Equal(t, "CNY", alloc.Status["invoice_currency"])
	})

	t.Run("unknown model does nothing", func(t *testing.T) {
		alloc := &models.Resource{
			Spec: models.JSONB{
				"pricing": map[string]interface{}{
					"model":      "negotiated",
					"unit_price": 10.0,
					"currency":   "USD",
				},
			},
			Status: models.JSONB{
				"usage_reported": 5.0,
			},
		}
		calculateAndSetInvoice(alloc)
		assert.Nil(t, alloc.Status["invoice_amount"])
	})

	t.Run("no pricing does nothing", func(t *testing.T) {
		alloc := &models.Resource{
			Spec:   models.JSONB{},
			Status: models.JSONB{"usage_reported": 5.0},
		}
		calculateAndSetInvoice(alloc)
		assert.Nil(t, alloc.Status["invoice_amount"])
	})

	t.Run("zero usage per_unit", func(t *testing.T) {
		alloc := &models.Resource{
			Spec: models.JSONB{
				"pricing": map[string]interface{}{
					"model":      "per_unit",
					"unit_price": 8.0,
					"currency":   "USDT",
				},
			},
			Status: models.JSONB{},
		}
		calculateAndSetInvoice(alloc)
		assert.Equal(t, 0.0, alloc.Status["invoice_amount"])
	})

	t.Run("string usage value (from CLI patch)", func(t *testing.T) {
		alloc := &models.Resource{
			Spec: models.JSONB{
				"pricing": map[string]interface{}{
					"model":      "per_unit",
					"unit_price": 8.0,
					"currency":   "USDT",
				},
			},
			Status: models.JSONB{
				"usage_reported": "2.5",
			},
		}
		calculateAndSetInvoice(alloc)
		assert.Equal(t, 20.0, alloc.Status["invoice_amount"])
	})

	t.Run("tiered model within first tier", func(t *testing.T) {
		alloc := &models.Resource{
			Spec: models.JSONB{
				"pricing": map[string]interface{}{
					"model":    "tiered",
					"currency": "USDT",
					"tiers": []interface{}{
						map[string]interface{}{"up_to": 10.0, "unit_price": 5.0},
						map[string]interface{}{"up_to": 50.0, "unit_price": 3.0},
						map[string]interface{}{"unit_price": 1.0},
					},
				},
			},
			Status: models.JSONB{"usage_reported": 8.0},
		}
		calculateAndSetInvoice(alloc)
		// 8 × 5 = 40
		assert.Equal(t, 40.0, alloc.Status["invoice_amount"])
		assert.Equal(t, "USDT", alloc.Status["invoice_currency"])
	})

	t.Run("tiered model spans two tiers", func(t *testing.T) {
		alloc := &models.Resource{
			Spec: models.JSONB{
				"pricing": map[string]interface{}{
					"model":    "tiered",
					"currency": "USDT",
					"tiers": []interface{}{
						map[string]interface{}{"up_to": 10.0, "unit_price": 5.0},
						map[string]interface{}{"up_to": 50.0, "unit_price": 3.0},
						map[string]interface{}{"unit_price": 1.0},
					},
				},
			},
			Status: models.JSONB{"usage_reported": 25.0},
		}
		calculateAndSetInvoice(alloc)
		// first 10 × 5 = 50, next 15 × 3 = 45 → total = 95
		assert.Equal(t, 95.0, alloc.Status["invoice_amount"])
	})

	t.Run("tiered model spans all tiers into unlimited", func(t *testing.T) {
		alloc := &models.Resource{
			Spec: models.JSONB{
				"pricing": map[string]interface{}{
					"model":    "tiered",
					"currency": "USDT",
					"tiers": []interface{}{
						map[string]interface{}{"up_to": 10.0, "unit_price": 5.0},
						map[string]interface{}{"up_to": 50.0, "unit_price": 3.0},
						map[string]interface{}{"unit_price": 1.0},
					},
				},
			},
			Status: models.JSONB{"usage_reported": 70.0},
		}
		calculateAndSetInvoice(alloc)
		// 10×5=50 + 40×3=120 + 20×1=20 → total = 190
		assert.Equal(t, 190.0, alloc.Status["invoice_amount"])
	})

	t.Run("tiered model zero usage", func(t *testing.T) {
		alloc := &models.Resource{
			Spec: models.JSONB{
				"pricing": map[string]interface{}{
					"model":    "tiered",
					"currency": "USDT",
					"tiers": []interface{}{
						map[string]interface{}{"up_to": 10.0, "unit_price": 5.0},
					},
				},
			},
			Status: models.JSONB{"usage_reported": 0.0},
		}
		calculateAndSetInvoice(alloc)
		assert.Equal(t, 0.0, alloc.Status["invoice_amount"])
	})

	t.Run("tiered model no tiers falls back to zero", func(t *testing.T) {
		alloc := &models.Resource{
			Spec: models.JSONB{
				"pricing": map[string]interface{}{
					"model":    "tiered",
					"currency": "USDT",
				},
			},
			Status: models.JSONB{"usage_reported": 10.0},
		}
		calculateAndSetInvoice(alloc)
		assert.Equal(t, 0.0, alloc.Status["invoice_amount"])
	})
}

// ---------- Utility helpers ----------

func TestToFloat(t *testing.T) {
	tests := []struct {
		name string
		val  interface{}
		want float64
	}{
		{"float64", 3.14, 3.14},
		{"float32", float32(2.5), 2.5},
		{"int", 42, 42.0},
		{"int64", int64(100), 100.0},
		{"string", "8.5", 8.5},
		{"invalid string", "abc", 0.0},
		{"nil", nil, 0.0},
		{"bool", true, 0.0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := toFloat(tt.val)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestSpecMap(t *testing.T) {
	spec := models.JSONB{
		"pricing": map[string]interface{}{
			"model":      "per_unit",
			"unit_price": 8.0,
		},
	}

	t.Run("existing key", func(t *testing.T) {
		m := specMap(spec, "pricing")
		assert.NotNil(t, m)
		assert.Equal(t, "per_unit", m["model"])
	})

	t.Run("missing key", func(t *testing.T) {
		m := specMap(spec, "capacity")
		assert.Nil(t, m)
	})

	t.Run("nil spec", func(t *testing.T) {
		m := specMap(nil, "pricing")
		assert.Nil(t, m)
	})
}

func TestSpecFloat(t *testing.T) {
	spec := models.JSONB{
		"amount": map[string]interface{}{
			"value": 4.0,
		},
	}

	t.Run("nested path", func(t *testing.T) {
		v := specFloat(spec, "amount", "value")
		assert.Equal(t, 4.0, v)
	})

	t.Run("missing path", func(t *testing.T) {
		v := specFloat(spec, "amount", "missing")
		assert.Equal(t, 0.0, v)
	})
}

func TestSpecBool(t *testing.T) {
	spec := models.JSONB{
		"require_manual_confirm": true,
	}

	assert.True(t, specBool(spec, "require_manual_confirm"))
	assert.False(t, specBool(spec, "nonexistent"))
	assert.False(t, specBool(nil, "anything"))
}

func TestStatusStr(t *testing.T) {
	status := models.JSONB{"phase": "active"}
	assert.Equal(t, "active", statusStr(status, "phase"))
	assert.Equal(t, "", statusStr(status, "missing"))
	assert.Equal(t, "", statusStr(nil, "phase"))
}

func TestEnsureLabels(t *testing.T) {
	t.Run("nil metadata", func(t *testing.T) {
		r := &models.Resource{}
		ensureLabels(r)
		labels, ok := r.Metadata["labels"].(map[string]interface{})
		assert.True(t, ok)
		assert.NotNil(t, labels)
	})

	t.Run("existing labels", func(t *testing.T) {
		r := &models.Resource{
			Metadata: models.JSONB{
				"labels": map[string]interface{}{"env": "prod"},
			},
		}
		ensureLabels(r)
		labels := r.Metadata["labels"].(map[string]interface{})
		assert.Equal(t, "prod", labels["env"])
	})
}

// ---------- Allocation CRUD integration ----------
// Note: These tests use in-memory SQLite which does not fully support
// PostgreSQL JSON operators (->>, ->'labels'->?). Some subtests that
// depend on JSON label queries will only pass against PostgreSQL.

func TestAllocationCreate(t *testing.T) {
	handler, testDB := setupTestHandler(t)

	// Create a BMS resource for the allocation to reference.
	bms := &models.Resource{
		APIVersion: "v1",
		Kind:       "BareMetalServer",
		Metadata: models.JSONB{
			"name":      "gpu-01",
			"namespace": "team-ops",
			"owner":     "uid-admin",
		},
		Spec: models.JSONB{
			"hostname": "10.0.1.100",
			"capacity": map[string]interface{}{
				"total":     8.0,
				"available": 8.0,
				"unit":      "A100",
			},
			"pricing": map[string]interface{}{
				"model":      "per_unit",
				"unit_price": 8.0,
				"currency":   "USDT",
				"unit":       "A100-hour",
			},
		},
	}
	require.NoError(t, testDB.Create(bms).Error)

	now := time.Now().UTC()

	t.Run("create allocation deducts capacity", func(t *testing.T) {
		body := map[string]interface{}{
			"apiVersion": "v1",
			"kind":       "Allocation",
			"metadata": map[string]interface{}{
				"name":      "alloc-test-001",
				"namespace": "team-ops",
				"labels": map[string]interface{}{
					"respool.consumer":      "alice",
					"respool.resource-kind": "BareMetalServer",
					"respool.resource-name": "gpu-01",
				},
			},
			"spec": map[string]interface{}{
				"resource_ref": map[string]interface{}{
					"kind":      "BareMetalServer",
					"name":      "gpu-01",
					"namespace": "team-ops",
				},
				"amount": map[string]interface{}{
					"value": 4.0,
					"unit":  "A100-hour",
				},
				"pricing": map[string]interface{}{
					"model":      "per_unit",
					"unit_price": 8.0,
					"currency":   "USDT",
				},
				"lease": map[string]interface{}{
					"start": now.Format(time.RFC3339),
				},
			},
		}
		bodyBytes, _ := json.Marshal(body)

		router := setupTestRouter(handler)
		router.POST("/:resource", func(c *gin.Context) {
			setUserContext(c, "admin", "admin")
			handler.CreateResource(c)
		})

		w := httptest.NewRecorder()
		req, _ := http.NewRequest("POST", "/allocations", bytes.NewBuffer(bodyBytes))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(w, req)

		assert.Equal(t, http.StatusCreated, w.Code)

		var result map[string]interface{}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))

		// Check phase is active.
		status, _ := result["status"].(map[string]interface{})
		assert.Equal(t, "active", status["phase"])

		// Check capacity deducted.
		var updatedBMS models.Resource
		require.NoError(t, testDB.First(&updatedBMS, "id = ?", bms.ID).Error)
		capacity := updatedBMS.Spec["capacity"].(map[string]interface{})
		assert.Equal(t, 4.0, capacity["available"])
	})

	t.Run("insufficient capacity returns 409", func(t *testing.T) {
		body := map[string]interface{}{
			"apiVersion": "v1",
			"kind":       "Allocation",
			"metadata": map[string]interface{}{
				"name":      "alloc-test-002",
				"namespace": "team-ops",
				"labels":    map[string]interface{}{},
			},
			"spec": map[string]interface{}{
				"resource_ref": map[string]interface{}{
					"kind":      "BareMetalServer",
					"name":      "gpu-01",
					"namespace": "team-ops",
				},
				"amount": map[string]interface{}{
					"value": 8.0,
					"unit":  "A100-hour",
				},
				"pricing": map[string]interface{}{
					"model":      "per_unit",
					"unit_price": 8.0,
					"currency":   "USDT",
				},
				"lease": map[string]interface{}{
					"start": now.Format(time.RFC3339),
				},
			},
		}
		bodyBytes, _ := json.Marshal(body)

		router := setupTestRouter(handler)
		router.POST("/:resource", func(c *gin.Context) {
			setUserContext(c, "admin", "admin")
			handler.CreateResource(c)
		})

		w := httptest.NewRecorder()
		req, _ := http.NewRequest("POST", "/allocations", bytes.NewBuffer(bodyBytes))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(w, req)

		assert.Equal(t, http.StatusConflict, w.Code)
		assert.Contains(t, w.Body.String(), "insufficient capacity")
	})

	t.Run("invalid spec returns 400", func(t *testing.T) {
		body := map[string]interface{}{
			"apiVersion": "v1",
			"kind":       "Allocation",
			"metadata": map[string]interface{}{
				"name":      "alloc-test-003",
				"namespace": "team-ops",
			},
			"spec": map[string]interface{}{
				// Missing resource_ref
				"amount": map[string]interface{}{
					"value": 1.0,
					"unit":  "A100-hour",
				},
			},
		}
		bodyBytes, _ := json.Marshal(body)

		router := setupTestRouter(handler)
		router.POST("/:resource", func(c *gin.Context) {
			setUserContext(c, "admin", "admin")
			handler.CreateResource(c)
		})

		w := httptest.NewRecorder()
		req, _ := http.NewRequest("POST", "/allocations", bytes.NewBuffer(bodyBytes))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(w, req)

		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
}

func TestAllocationPhaseUpdate(t *testing.T) {
	handler, testDB := setupTestHandler(t)

	// Create BMS.
	bms := &models.Resource{
		APIVersion: "v1",
		Kind:       "BareMetalServer",
		Metadata: models.JSONB{
			"name":      "gpu-02",
			"namespace": "team-ops",
			"owner":     "uid-admin",
		},
		Spec: models.JSONB{
			"capacity": map[string]interface{}{
				"total":     8.0,
				"available": 4.0,
				"unit":      "A100",
			},
		},
	}
	require.NoError(t, testDB.Create(bms).Error)

	// Create an active allocation.
	alloc := &models.Resource{
		APIVersion: "v1",
		Kind:       "Allocation",
		Metadata: models.JSONB{
			"name":      "alloc-phase-001",
			"namespace": "team-ops",
			"owner":     "uid-admin",
			"labels": map[string]interface{}{
				"respool.phase": "active",
			},
		},
		Spec: models.JSONB{
			"resource_ref": map[string]interface{}{
				"kind":      "BareMetalServer",
				"name":      "gpu-02",
				"namespace": "team-ops",
			},
			"amount": map[string]interface{}{
				"value": 4.0,
				"unit":  "A100-hour",
			},
			"pricing": map[string]interface{}{
				"model":      "per_unit",
				"unit_price": 8.0,
				"currency":   "USDT",
			},
		},
		Status: models.JSONB{
			"phase":          "active",
			"usage_reported": 2.5,
		},
	}
	require.NoError(t, testDB.Create(alloc).Error)

	t.Run("release restores capacity and calculates invoice", func(t *testing.T) {
		body := map[string]interface{}{
			"apiVersion": "v1",
			"kind":       "Allocation",
			"metadata":   alloc.Metadata,
			"spec":       alloc.Spec,
			"status": map[string]interface{}{
				"phase":          "released",
				"usage_reported": 2.5,
				"release_reason": "completed",
			},
		}
		bodyBytes, _ := json.Marshal(body)

		router := setupTestRouter(handler)
		router.PUT("/:resource/:name", func(c *gin.Context) {
			setUserContext(c, "admin", "admin")
			handler.UpdateResource(c)
		})

		w := httptest.NewRecorder()
		req, _ := http.NewRequest("PUT", "/allocations/alloc-phase-001?namespace=team-ops", bytes.NewBuffer(bodyBytes))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(w, req)

		if !assert.Equal(t, http.StatusOK, w.Code) {
			t.Logf("Response body: %s", w.Body.String())
			return
		}

		var result map[string]interface{}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
		status, ok := result["status"].(map[string]interface{})
		require.True(t, ok, "status should be a map, got: %v", result)
		assert.Equal(t, "released", status["phase"])
		assert.Equal(t, 20.0, status["invoice_amount"])
		assert.Equal(t, "USDT", status["invoice_currency"])

		// Verify capacity restored.
		var updatedBMS models.Resource
		require.NoError(t, testDB.First(&updatedBMS, "id = ?", bms.ID).Error)
		capacity, ok := updatedBMS.Spec["capacity"].(map[string]interface{})
		require.True(t, ok)
		assert.Equal(t, 8.0, capacity["available"])
	})

	t.Run("invalid phase transition returns 400", func(t *testing.T) {
		// alloc-phase-001 is now "released", trying to set back to "active"
		body := map[string]interface{}{
			"apiVersion": "v1",
			"kind":       "Allocation",
			"metadata":   alloc.Metadata,
			"spec":       alloc.Spec,
			"status": map[string]interface{}{
				"phase": "active",
			},
		}
		bodyBytes, _ := json.Marshal(body)

		router := setupTestRouter(handler)
		router.PUT("/:resource/:name", func(c *gin.Context) {
			setUserContext(c, "admin", "admin")
			handler.UpdateResource(c)
		})

		w := httptest.NewRecorder()
		req, _ := http.NewRequest("PUT", "/allocations/alloc-phase-001?namespace=team-ops", bytes.NewBuffer(bodyBytes))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(w, req)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.Contains(t, w.Body.String(), "invalid phase transition")
	})
}

// ---------- Quota check ----------
// This test requires PostgreSQL-compatible JSON label queries
// (metadata->'labels'->? = ?). SQLite does not support this syntax,
// so we skip when running against SQLite. The quota logic is verified
// in E2E tests against PostgreSQL (TC-OS-013).

func TestAllocationQuotaCheck(t *testing.T) {
	t.Skip("requires PostgreSQL JSON label query support (metadata->'labels'->? = ?)")
	handler, testDB := setupTestHandler(t)

	// Create BMS resource.
	bms := &models.Resource{
		APIVersion: "v1",
		Kind:       "BareMetalServer",
		Metadata: models.JSONB{
			"name":      "gpu-quota",
			"namespace": "team-ops",
			"owner":     "uid-admin",
		},
		Spec: models.JSONB{
			"capacity": map[string]interface{}{
				"total":     100.0,
				"available": 100.0,
			},
		},
	}
	require.NoError(t, testDB.Create(bms).Error)

	// Create quota config.
	quota := &models.Resource{
		APIVersion: "v1",
		Kind:       "Config",
		Metadata: models.JSONB{
			"name":      "respool-quota-bob",
			"namespace": "team-ops",
			"owner":     "uid-admin",
		},
		Spec: models.JSONB{
			"max_active_allocations": 1.0,
		},
	}
	require.NoError(t, testDB.Create(quota).Error)

	// Create one active allocation for bob.
	existing := &models.Resource{
		APIVersion: "v1",
		Kind:       "Allocation",
		Metadata: models.JSONB{
			"name":      "alloc-bob-existing",
			"namespace": "team-ops",
			"owner":     "uid-admin",
			"labels": map[string]interface{}{
				"respool.consumer": "bob",
				"respool.phase":    "active",
			},
		},
		Spec: models.JSONB{
			"resource_ref": map[string]interface{}{
				"kind": "BareMetalServer", "name": "gpu-quota", "namespace": "team-ops",
			},
			"amount":  map[string]interface{}{"value": 1.0, "unit": "A100-hour"},
			"pricing": map[string]interface{}{"model": "fixed", "unit_price": 10.0, "currency": "USDT"},
			"lease":   map[string]interface{}{"start": time.Now().UTC().Format(time.RFC3339)},
		},
		Status: models.JSONB{"phase": "active"},
	}
	require.NoError(t, testDB.Create(existing).Error)

	t.Run("quota exceeded returns 403", func(t *testing.T) {
		now := time.Now().UTC()
		body := map[string]interface{}{
			"apiVersion": "v1",
			"kind":       "Allocation",
			"metadata": map[string]interface{}{
				"name":      "alloc-bob-new",
				"namespace": "team-ops",
				"labels": map[string]interface{}{
					"respool.consumer": "bob",
				},
			},
			"spec": map[string]interface{}{
				"resource_ref": map[string]interface{}{
					"kind": "BareMetalServer", "name": "gpu-quota", "namespace": "team-ops",
				},
				"amount":  map[string]interface{}{"value": 1.0, "unit": "A100-hour"},
				"pricing": map[string]interface{}{"model": "fixed", "unit_price": 10.0, "currency": "USDT"},
				"lease":   map[string]interface{}{"start": now.Format(time.RFC3339)},
			},
		}
		bodyBytes, _ := json.Marshal(body)

		router := setupTestRouter(handler)
		router.POST("/:resource", func(c *gin.Context) {
			setUserContext(c, "admin", "admin")
			handler.CreateResource(c)
		})

		w := httptest.NewRecorder()
		req, _ := http.NewRequest("POST", "/allocations", bytes.NewBuffer(bodyBytes))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(w, req)

		assert.Equal(t, http.StatusForbidden, w.Code)
		assert.Contains(t, w.Body.String(), "quota exceeded")
	})
}
