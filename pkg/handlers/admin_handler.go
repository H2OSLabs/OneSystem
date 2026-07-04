package handlers

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/h2os/onesystem/pkg/db"
	"github.com/h2os/onesystem/pkg/eventbus"
	"github.com/h2os/onesystem/pkg/models"
	"gorm.io/gorm"
)

// AdminHandler serves admin dashboard aggregation and management endpoints.
type AdminHandler struct {
	repo   *db.ResourceRepository
	nsRepo *db.NamespaceRepository
	gormDB *gorm.DB
	bus    eventbus.Bus
}

// NewAdminHandler creates a new AdminHandler.
func NewAdminHandler(repo *db.ResourceRepository, nsRepo *db.NamespaceRepository, gormDB *gorm.DB, bus eventbus.Bus) *AdminHandler {
	return &AdminHandler{repo: repo, nsRepo: nsRepo, gormDB: gormDB, bus: bus}
}

// ---------- Dashboard Stats ----------

// KindCount holds a kind and its count.
type KindCount struct {
	Kind  string `json:"kind"`
	Count int64  `json:"count"`
}

// GetStats returns aggregated resource statistics.
func (h *AdminHandler) GetStats(c *gin.Context) {
	var totalResources int64
	h.gormDB.Model(&models.Resource{}).Count(&totalResources)

	// Count by kind
	var kindCounts []KindCount
	h.gormDB.Model(&models.Resource{}).
		Select("kind, count(*) as count").
		Group("kind").
		Order("count DESC").
		Find(&kindCounts)

	byKind := make(map[string]int64)
	for _, kc := range kindCounts {
		byKind[kc.Kind] = kc.Count
	}

	var totalNamespaces int64
	h.gormDB.Model(&models.Namespace{}).Count(&totalNamespaces)

	var totalUsers int64
	h.gormDB.Model(&models.Resource{}).Where("LOWER(kind) = ?", "user").Count(&totalUsers)

	var activeAllocations int64
	h.gormDB.Model(&models.Resource{}).
		Where("LOWER(kind) = ? AND status->>'phase' = ?", "allocation", "active").
		Count(&activeAllocations)

	c.JSON(http.StatusOK, gin.H{
		"total_resources":    totalResources,
		"by_kind":            byKind,
		"total_namespaces":   totalNamespaces,
		"total_users":        totalUsers,
		"active_allocations": activeAllocations,
	})
}

// GetCapacityStats returns ResPool capacity overview.
func (h *AdminHandler) GetCapacityStats(c *gin.Context) {
	type CapacityStat struct {
		Namespace string  `json:"namespace"`
		CPU       float64 `json:"cpu"`
		Memory    float64 `json:"memory"`
		GPU       float64 `json:"gpu"`
		CPUUsed   float64 `json:"cpu_used"`
		MemUsed   float64 `json:"memory_used"`
		GPUUsed   float64 `json:"gpu_used"`
	}

	// Query allocations with active phase grouped by namespace
	var results []struct {
		Namespace string
		CPUSum    float64
		MemSum    float64
		GPUSum    float64
	}

	h.gormDB.Model(&models.Resource{}).
		Select(`
			COALESCE(metadata->>'namespace', 'default') as namespace,
			COALESCE(SUM((spec->>'cpu')::numeric), 0) as cpu_sum,
			COALESCE(SUM((spec->>'memory')::numeric), 0) as mem_sum,
			COALESCE(SUM((spec->>'gpu')::numeric), 0) as gpu_sum
		`).
		Where("LOWER(kind) = ? AND status->>'phase' = ?", "allocation", "active").
		Group("namespace").
		Find(&results)

	stats := make([]CapacityStat, 0, len(results))
	for _, r := range results {
		stats = append(stats, CapacityStat{
			Namespace: r.Namespace,
			CPUUsed:   r.CPUSum,
			MemUsed:   r.MemSum,
			GPUUsed:   r.GPUSum,
		})
	}

	c.JSON(http.StatusOK, gin.H{"capacity": stats})
}

// GetNamespaceStats returns per-namespace resource counts.
func (h *AdminHandler) GetNamespaceStats(c *gin.Context) {
	type NSStat struct {
		Namespace string `json:"namespace"`
		Count     int64  `json:"count"`
	}

	var results []NSStat
	h.gormDB.Model(&models.Resource{}).
		Select("COALESCE(metadata->>'namespace', 'default') as namespace, count(*) as count").
		Group("namespace").
		Order("count DESC").
		Find(&results)

	c.JSON(http.StatusOK, gin.H{"namespaces": results})
}

// ---------- Audit Logs ----------

// ListAuditLogs returns paginated audit logs with optional filters.
func (h *AdminHandler) ListAuditLogs(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "20"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}

	query := h.gormDB.Model(&models.AuditLog{})

	// Optional filters
	if action := c.Query("action"); action != "" {
		query = query.Where("action = ?", action)
	}
	if kind := c.Query("kind"); kind != "" {
		query = query.Where("kind = ?", kind)
	}
	if ns := c.Query("namespace"); ns != "" {
		query = query.Where("namespace = ?", ns)
	}
	if userID := c.Query("user_id"); userID != "" {
		query = query.Where("user_id = ?", userID)
	}
	if from := c.Query("from"); from != "" {
		query = query.Where("timestamp >= ?", from)
	}
	if to := c.Query("to"); to != "" {
		query = query.Where("timestamp <= ?", to)
	}

	var total int64
	query.Count(&total)

	var logs []models.AuditLog
	query.Order("timestamp DESC").
		Offset((page - 1) * size).
		Limit(size).
		Find(&logs)

	c.JSON(http.StatusOK, models.AuditLogList{
		Items: logs,
		Total: total,
		Page:  page,
		Size:  size,
	})
}

// ---------- Bulk Operations ----------

// BulkDeleteRequest defines the body for bulk delete.
type BulkDeleteRequest struct {
	Kind string   `json:"kind" binding:"required"`
	IDs  []string `json:"ids" binding:"required"`
}

// BulkDelete deletes multiple resources by ID.
func (h *AdminHandler) BulkDelete(c *gin.Context) {
	var req BulkDeleteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	deleted := 0
	var errors []string
	for _, id := range req.IDs {
		result := h.gormDB.Where("id = ? AND LOWER(kind) = ?", id, strings.ToLower(req.Kind)).Delete(&models.Resource{})
		if result.Error != nil {
			errors = append(errors, id+": "+result.Error.Error())
		} else if result.RowsAffected > 0 {
			deleted++
		}
	}

	// Publish audit event
	if h.bus != nil {
		userID, _ := c.Get("user_id")
		email, _ := c.Get("user_email")
		_ = h.bus.Publish(c.Request.Context(), "admin.bulk_delete", map[string]interface{}{
			"user_id": userID, "user_email": email,
			"kind": req.Kind, "count": deleted,
		})
	}

	c.JSON(http.StatusOK, gin.H{"deleted": deleted, "errors": errors})
}

// BulkMoveRequest defines the body for bulk namespace move.
type BulkMoveRequest struct {
	IDs       []string `json:"ids" binding:"required"`
	Namespace string   `json:"namespace" binding:"required"`
}

// BulkMove moves multiple resources to a target namespace.
func (h *AdminHandler) BulkMove(c *gin.Context) {
	var req BulkMoveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	moved := 0
	var errors []string
	for _, id := range req.IDs {
		result := h.gormDB.Model(&models.Resource{}).
			Where("id = ?", id).
			Update("metadata", gorm.Expr("jsonb_set(metadata, '{namespace}', to_jsonb(?::text))", req.Namespace))
		if result.Error != nil {
			errors = append(errors, id+": "+result.Error.Error())
		} else if result.RowsAffected > 0 {
			moved++
		}
	}

	c.JSON(http.StatusOK, gin.H{"moved": moved, "namespace": req.Namespace, "errors": errors})
}

// ---------- System Status ----------

// GetDriverStatus returns registered driver health status.
func (h *AdminHandler) GetDriverStatus(c *gin.Context) {
	// Query distinct driver kinds and count resources per driver-related kind
	driverKinds := []string{"VM", "Container", "ECS", "IncusInstance", "Machine", "BareMetalServer"}
	statuses := make([]gin.H, 0, len(driverKinds))

	for _, kind := range driverKinds {
		var count int64
		h.gormDB.Model(&models.Resource{}).Where("LOWER(kind) = ?", strings.ToLower(kind)).Count(&count)
		statuses = append(statuses, gin.H{
			"kind":            kind,
			"resource_count":  count,
			"status":          "available",
		})
	}

	c.JSON(http.StatusOK, gin.H{"drivers": statuses})
}

// GetEventBusStats returns EventBus queue statistics (placeholder).
func (h *AdminHandler) GetEventBusStats(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"type":        "memory",
		"status":      "running",
		"subscribers": "N/A",
	})
}
