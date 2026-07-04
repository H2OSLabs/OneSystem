package agent

import (
	"log"
	"os"
	"path/filepath"
	"time"
)

const (
	// SessionDir is the directory where SSH session recordings are stored.
	SessionDir = "/var/log/ssh-sessions"
	// SessionUploadInterval is how often the agent scans for completed sessions.
	SessionUploadInterval = 5 * time.Minute
	// SessionIdleTimeout is how long a .cast file must be unmodified before upload.
	SessionIdleTimeout = 60 * time.Second
)

// sessionUploadLoop periodically scans for completed session recordings and uploads them.
func (a *Agent) sessionUploadLoop() {
	// Initial scan after a short delay
	time.Sleep(30 * time.Second)
	a.scanAndUploadSessions()

	ticker := time.NewTicker(SessionUploadInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			a.scanAndUploadSessions()
		case <-a.ctx.Done():
			return
		}
	}
}

// scanAndUploadSessions finds completed .cast files and uploads them.
func (a *Agent) scanAndUploadSessions() {
	entries, err := os.ReadDir(SessionDir)
	if err != nil {
		// Directory may not exist yet; that's fine.
		return
	}

	now := time.Now()
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if filepath.Ext(entry.Name()) != ".cast" {
			continue
		}

		filePath := filepath.Join(SessionDir, entry.Name())
		info, err := entry.Info()
		if err != nil {
			continue
		}

		// Only upload if the file hasn't been modified for SessionIdleTimeout
		if now.Sub(info.ModTime()) < SessionIdleTimeout {
			continue
		}

		// Skip empty files
		if info.Size() == 0 {
			continue
		}

		log.Printf("[agent] Uploading session recording: %s", entry.Name())
		if err := a.client.UploadSession(filePath); err != nil {
			log.Printf("[agent] Failed to upload session %s: %v", entry.Name(), err)
			continue
		}

		// Delete local file after successful upload
		if err := os.Remove(filePath); err != nil {
			log.Printf("[agent] Failed to delete uploaded session %s: %v", entry.Name(), err)
		} else {
			log.Printf("[agent] Uploaded and deleted session: %s", entry.Name())
		}
	}
}
