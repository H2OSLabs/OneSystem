package models

import "time"

// SSHSession records metadata and content of an SSH session recording.
// Recordings are in asciinema asciicast v2 format (.cast files).
type SSHSession struct {
	ID        string    `gorm:"type:uuid;primaryKey" json:"id"`
	Node      string    `gorm:"type:varchar(255);index" json:"node"`
	Username  string    `gorm:"type:varchar(255);index" json:"username"`
	Namespace string    `gorm:"type:varchar(255);index" json:"namespace"`
	StartedAt time.Time `gorm:"index" json:"started_at"`
	EndedAt   time.Time `json:"ended_at"`
	Duration  float64   `json:"duration"`          // seconds
	Size      int64     `json:"size"`              // bytes of recording
	Recording []byte    `gorm:"type:bytea" json:"-"` // asciicast content (not in list responses)
	CreatedAt time.Time `gorm:"autoCreateTime" json:"created_at"`
}
