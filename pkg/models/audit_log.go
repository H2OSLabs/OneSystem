package models

import "time"

// AuditLog records administrative and resource operations for audit trail.
type AuditLog struct {
	ID        uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	Timestamp time.Time `gorm:"index;not null;default:now()" json:"timestamp"`
	UserID    string    `gorm:"type:varchar(64);index" json:"user_id"`
	UserEmail string    `gorm:"type:varchar(255)" json:"user_email"`
	Action    string    `gorm:"type:varchar(32);index;not null" json:"action"` // create, update, delete, login, logout, bulk_delete, bulk_move
	Kind      string    `gorm:"type:varchar(64);index" json:"kind"`
	Name      string    `gorm:"type:varchar(255)" json:"name"`
	Namespace string    `gorm:"type:varchar(128);index" json:"namespace"`
	Detail    JSONB     `gorm:"type:jsonb" json:"detail,omitempty"`
	IP        string    `gorm:"type:varchar(45)" json:"ip"`
}

// TableName overrides the default table name
func (AuditLog) TableName() string {
	return "audit_logs"
}

// AuditLogList represents a paginated list of audit logs.
type AuditLogList struct {
	Items []AuditLog `json:"items"`
	Total int64      `json:"total"`
	Page  int        `json:"page"`
	Size  int        `json:"size"`
}
