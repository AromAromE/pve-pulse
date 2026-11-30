//go:build embedui

package webui

import (
	"embed"
	"io/fs"
	"net/http"
)

// dist is produced by `make web` (Vite writes straight into it) and baked into
// release and Docker builds with `-tags embedui`.
//
//go:embed all:dist
var dist embed.FS

// Handler serves the dashboard compiled into the binary.
func Handler() http.Handler {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // impossible: the embedded tree is checked at compile time
	}
	return handler(sub)
}
