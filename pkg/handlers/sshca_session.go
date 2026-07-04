package handlers

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/h2os/onesystem/pkg/db"
	"github.com/h2os/onesystem/pkg/models"
)

// SSHSessionHandler handles SSH session recording upload, listing, and replay.
type SSHSessionHandler struct {
	db *db.SessionRepository
}

// NewSSHSessionHandler creates a new SSHSessionHandler.
func NewSSHSessionHandler(repo *db.SessionRepository) *SSHSessionHandler {
	return &SSHSessionHandler{db: repo}
}

// UploadSession handles POST /api/v1/sshca/sessions
// Called by node cron to upload asciinema .cast recordings.
// Accepts multipart/form-data with fields: file, node.
func (h *SSHSessionHandler) UploadSession(c *gin.Context) {
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "file field required"})
		return
	}
	defer file.Close()

	node := c.PostForm("node")
	if node == "" {
		node = "unknown"
	}

	// Read file content
	data, err := io.ReadAll(file)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to read file"})
		return
	}

	// Parse asciicast header to extract metadata
	username, startedAt, duration := parseAsciicastMeta(data)

	session := &models.SSHSession{
		ID:        uuid.New().String(),
		Node:      node,
		Username:  username,
		StartedAt: startedAt,
		EndedAt:   startedAt.Add(time.Duration(duration * float64(time.Second))),
		Duration:  duration,
		Size:      int64(len(data)),
		Recording: data,
	}

	// Try to get namespace from auth context (MachineToken auth may set this)
	if ns, exists := c.Get("namespace"); exists {
		session.Namespace = ns.(string)
	}

	if err := h.db.CreateSession(session); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save session"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"id":       session.ID,
		"node":     session.Node,
		"username": session.Username,
		"duration": session.Duration,
		"size":     header.Size,
	})
}

// ListSessions handles GET /api/v1/sshca/sessions
// Query params: node, username, namespace, page, size
func (h *SSHSessionHandler) ListSessions(c *gin.Context) {
	node := c.Query("node")
	username := c.Query("username")
	namespace := c.Query("namespace")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "20"))

	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}

	sessions, total, err := h.db.ListSessions(node, username, namespace, page, size)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list sessions"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"items": sessions,
		"total": total,
		"page":  page,
		"size":  size,
	})
}

// GetSession handles GET /api/v1/sshca/sessions/:id
// Returns session metadata (without recording content).
func (h *SSHSessionHandler) GetSession(c *gin.Context) {
	id := c.Param("id")
	session, err := h.db.GetSession(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return
	}

	c.JSON(http.StatusOK, session)
}

// ReplaySession handles GET /api/v1/sshca/sessions/:id/replay
// Returns the raw asciicast recording for playback.
func (h *SSHSessionHandler) ReplaySession(c *gin.Context) {
	id := c.Param("id")
	recording, err := h.db.GetSessionRecording(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return
	}

	c.Header("Content-Type", "application/x-asciicast")
	c.Header("Content-Disposition", "inline; filename=\"session-"+id+".cast\"")
	c.Data(http.StatusOK, "application/x-asciicast", recording)
}

// DeleteSession handles DELETE /api/v1/sshca/sessions/:id
func (h *SSHSessionHandler) DeleteSession(c *gin.Context) {
	id := c.Param("id")
	if err := h.db.DeleteSession(id); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "session deleted"})
}

// parseAsciicastMeta extracts username, timestamp, and duration from asciicast v2 header.
// Asciicast v2 format: first line is a JSON header, followed by event lines.
// Header example: {"version": 2, "width": 80, "height": 24, "timestamp": 1711234567, "env": {"USER": "alice"}}
func parseAsciicastMeta(data []byte) (username string, startedAt time.Time, duration float64) {
	username = "unknown"
	startedAt = time.Now()

	scanner := bufio.NewScanner(bytes.NewReader(data))

	// Parse header (first line)
	if scanner.Scan() {
		var header struct {
			Version   int     `json:"version"`
			Timestamp int64   `json:"timestamp"`
			Duration  float64 `json:"duration"`
			Env       struct {
				User string `json:"USER"`
			} `json:"env"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &header); err == nil {
			if header.Env.User != "" {
				username = header.Env.User
			}
			if header.Timestamp > 0 {
				startedAt = time.Unix(header.Timestamp, 0)
			}
			if header.Duration > 0 {
				duration = header.Duration
				return
			}
		}
	}

	// If duration not in header, calculate from last event timestamp
	var lastTs float64
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		// Event format: [timestamp, type, data]
		var event []interface{}
		if err := json.Unmarshal(line, &event); err == nil && len(event) >= 1 {
			if ts, ok := event[0].(float64); ok {
				lastTs = ts
			}
		}
	}
	duration = lastTs

	return
}
