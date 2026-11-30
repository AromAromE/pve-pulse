//go:build !embedui

package webui

import "net/http"

const notBuiltMessage = `PVE-Pulse API is running.

The dashboard was not compiled into this binary.
Run "make web" and rebuild with -tags embedui (Docker does this automatically).
`

// Handler returns a placeholder so `go run ./cmd/server` works without Node.
func Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(notBuiltMessage))
	})
}
