// Package webui serves the dashboard either from an embedded filesystem
// (build tag embedui) or a small placeholder when the UI was not compiled in.
package webui

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// handler serves a single-page app from fsys. Unknown paths fall back to
// index.html so a deep link survives a refresh instead of 404ing.
func handler(fsys fs.FS) http.Handler {
	files := http.FileServer(http.FS(fsys))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" || name == "." {
			name = "index.html"
		}

		// Vite fingerprints asset names, so they can be cached forever.
		// index.html must never be cached or a deploy serves stale JS.
		if strings.HasPrefix(name, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}

		if _, err := fs.Stat(fsys, name); err != nil {
			http.ServeFileFS(w, r, fsys, "index.html")
			return
		}

		files.ServeHTTP(w, r)
	})
}
