//go:build !admin_embed

package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// newSPAHandler creates an http.Handler that serves an SPA from disk.
// prefix is the URL prefix (e.g. "/admin"), dirs are candidate dist directories.
func newSPAHandler(prefix string, dirs ...string) http.Handler {
	var distDir string
	for _, d := range dirs {
		if _, err := os.Stat(d); err == nil {
			distDir = d
			break
		}
	}
	if distDir == "" {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write([]byte(`<!DOCTYPE html><html><body style="font-family:sans-serif;padding:40px">
<h2>OneSystem</h2><p>UI not built. Run <code>make build-with-admin</code> and restart.</p></body></html>`))
		})
	}

	absDir, _ := filepath.Abs(distDir)
	indexBytes, _ := os.ReadFile(filepath.Join(absDir, "index.html"))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		relPath := strings.TrimPrefix(r.URL.Path, prefix+"/")
		if relPath != "" && relPath != r.URL.Path {
			filePath := filepath.Join(absDir, filepath.Clean(relPath))
			if info, err := os.Stat(filePath); err == nil && !info.IsDir() {
				http.ServeFile(w, r, filePath)
				return
			}
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(indexBytes)
	})
}

func newAdminSPAHandler() http.Handler {
	return newSPAHandler("/admin",
		filepath.Join("web", "admin", "dist"),
		filepath.Join("cmd", "api-server", "admin_dist"),
	)
}

func newConsoleSPAHandler() http.Handler {
	return newSPAHandler("/console",
		filepath.Join("web", "console", "dist"),
		filepath.Join("cmd", "api-server", "console_dist"),
	)
}
