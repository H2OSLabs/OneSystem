package handlers

import (
	"github.com/gin-gonic/gin"
	"github.com/h2os/onesystem/pkg/eventbus"
	"github.com/h2os/onesystem/pkg/extension"
)

// publishAudit publishes an AuditEvent to the EventBus if bus is non-nil.
// Extracts user_id, user_email, and client IP from the Gin context.
func publishAudit(c *gin.Context, bus eventbus.Bus, action, kind, name, namespace string, detail map[string]interface{}) {
	if bus == nil {
		return
	}
	userID, _ := c.Get("user_id")
	userEmail, _ := c.Get("user_email")
	userName, _ := c.Get("user")

	uid, _ := userID.(string)
	uemail, _ := userEmail.(string)
	uname, _ := userName.(string)

	// Fallback: if email is empty, use username or phone
	if uemail == "" {
		uemail = uname
	}

	_ = bus.Publish(c.Request.Context(), "audit."+action, &extension.AuditEvent{
		UserID:    uid,
		UserEmail: uemail,
		Action:    action,
		Kind:      kind,
		Name:      name,
		Namespace: namespace,
		Detail:    detail,
		IP:        c.ClientIP(),
	})
}
