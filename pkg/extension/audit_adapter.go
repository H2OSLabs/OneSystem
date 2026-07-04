package extension

import (
	"context"
	"log"
	"time"

	"github.com/h2os/onesystem/pkg/eventbus"
	"github.com/h2os/onesystem/pkg/models"
	"gorm.io/gorm"
)

// AuditEvent carries data for an audit log entry published via EventBus.
type AuditEvent struct {
	UserID    string
	UserEmail string
	Action    string
	Kind      string
	Name      string
	Namespace string
	Detail    map[string]interface{}
	IP        string
}

// AuditAdapter subscribes to EventBus topics and persists audit logs.
type AuditAdapter struct {
	bus eventbus.Bus
	db  *gorm.DB
}

// NewAuditAdapter creates a new AuditAdapter.
func NewAuditAdapter(bus eventbus.Bus, db *gorm.DB) *AuditAdapter {
	return &AuditAdapter{bus: bus, db: db}
}

// Register subscribes to resource and auth events.
func (a *AuditAdapter) Register() error {
	topics := []string{
		// Explicit audit events (with full user context)
		"audit.create",
		"audit.update",
		"audit.delete",
		"audit.login",
		"audit.logout",
		"audit.bulk_delete",
		"audit.bulk_move",
		"audit.namespace_create",
		"audit.namespace_delete",
		"audit.member_add",
		"audit.member_remove",
	}
	for _, topic := range topics {
		if err := a.bus.Subscribe(topic, a.handleEvent); err != nil {
			return err
		}
	}
	log.Println("[AuditAdapter] Registered for audit events")
	return nil
}

func (a *AuditAdapter) handleEvent(ctx context.Context, event interface{}) error {
	switch e := event.(type) {
	case *AuditEvent:
		return a.writeLog(e)
	case AuditEvent:
		return a.writeLog(&e)
	case *models.Resource:
		// Infer action from topic — fallback, prefer explicit AuditEvent
		return a.writeLog(&AuditEvent{
			Action:    "resource_event",
			Kind:      e.Kind,
			Name:      e.GetName(),
			Namespace: e.GetNamespace(),
		})
	}
	return nil
}

func (a *AuditAdapter) writeLog(e *AuditEvent) error {
	entry := models.AuditLog{
		Timestamp: time.Now().UTC(),
		UserID:    e.UserID,
		UserEmail: e.UserEmail,
		Action:    e.Action,
		Kind:      e.Kind,
		Name:      e.Name,
		Namespace: e.Namespace,
		Detail:    models.JSONB(e.Detail),
		IP:        e.IP,
	}
	if err := a.db.Create(&entry).Error; err != nil {
		log.Printf("[AuditAdapter] Failed to write audit log: %v", err)
		return err
	}
	return nil
}
