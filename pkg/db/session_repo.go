package db

import (
	"github.com/h2os/onesystem/pkg/models"
	"gorm.io/gorm"
)

// SessionRepository handles SSH session recording CRUD.
type SessionRepository struct {
	db *gorm.DB
}

// NewSessionRepository creates a new SessionRepository.
func NewSessionRepository(db *gorm.DB) *SessionRepository {
	return &SessionRepository{db: db}
}

// CreateSession saves a new session recording.
func (r *SessionRepository) CreateSession(session *models.SSHSession) error {
	return r.db.Create(session).Error
}

// GetSession returns session metadata (without recording content).
func (r *SessionRepository) GetSession(id string) (*models.SSHSession, error) {
	var session models.SSHSession
	err := r.db.Select("id, node, username, namespace, started_at, ended_at, duration, size, created_at").
		Where("id = ?", id).First(&session).Error
	return &session, err
}

// GetSessionRecording returns the raw recording bytes for a session.
func (r *SessionRepository) GetSessionRecording(id string) ([]byte, error) {
	var session models.SSHSession
	err := r.db.Select("recording").Where("id = ?", id).First(&session).Error
	if err != nil {
		return nil, err
	}
	return session.Recording, nil
}

// ListSessions returns paginated session metadata, filtered by node/username/namespace.
func (r *SessionRepository) ListSessions(node, username, namespace string, page, size int) ([]models.SSHSession, int64, error) {
	query := r.db.Model(&models.SSHSession{})

	if node != "" {
		query = query.Where("node = ?", node)
	}
	if username != "" {
		query = query.Where("username = ?", username)
	}
	if namespace != "" {
		query = query.Where("namespace = ?", namespace)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var sessions []models.SSHSession
	offset := (page - 1) * size
	err := query.
		Select("id, node, username, namespace, started_at, ended_at, duration, size, created_at").
		Order("started_at DESC").
		Offset(offset).Limit(size).
		Find(&sessions).Error

	return sessions, total, err
}

// DeleteSession removes a session recording.
func (r *SessionRepository) DeleteSession(id string) error {
	result := r.db.Where("id = ?", id).Delete(&models.SSHSession{})
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return result.Error
}
