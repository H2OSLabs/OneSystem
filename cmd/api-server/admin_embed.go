//go:build admin_embed

package main

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed all:admin_dist
var adminFS embed.FS

//go:embed all:console_dist
var consoleFS embed.FS

func newEmbedSPAHandler(prefix string, embedFS embed.FS, subDir string) http.Handler {
	subFS, err := fs.Sub(embedFS, subDir)
	if err != nil {
		return http.NotFoundHandler()
	}
	indexBytes, _ := fs.ReadFile(subFS, "index.html")

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		relPath := strings.TrimPrefix(r.URL.Path, prefix+"/")
		if relPath != "" && relPath != r.URL.Path {
			if f, err := subFS.Open(relPath); err == nil {
				f.Close()
				http.ServeFileFS(w, r, subFS, relPath)
				return
			}
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(indexBytes)
	})
}

func newAdminSPAHandler() http.Handler {
	return newEmbedSPAHandler("/admin", adminFS, "admin_dist")
}

func newConsoleSPAHandler() http.Handler {
	return newEmbedSPAHandler("/console", consoleFS, "console_dist")
}
