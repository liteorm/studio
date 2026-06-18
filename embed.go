package studio

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

// webFS holds the embedded frontend. web/fallback is the dependency-free UI that
// always ships; web/dist is the compiled (Prisma Studio-based) bundle, committed
// when built. Only these two subtrees are embedded.
//
//go:embed all:web/dist
//go:embed web/fallback
var webFS embed.FS

// uiHandler serves the built SPA from web/dist when present, otherwise the
// fallback UI. Client-side routes (paths that are not embedded files) fall back
// to index.html.
func uiHandler() http.Handler {
	root, _ := fs.Sub(webFS, "web/fallback")
	if dist, err := fs.Sub(webFS, "web/dist"); err == nil {
		if _, err := fs.Stat(dist, "index.html"); err == nil {
			root = dist // a real build is present — prefer it
		}
	}
	fileServer := http.FileServer(http.FS(root))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upath := strings.TrimPrefix(r.URL.Path, "/")
		if upath == "" {
			upath = "index.html"
		}
		if _, err := fs.Stat(root, upath); err != nil {
			// Not an embedded asset → hand the SPA entry so client routing works.
			r = r.Clone(r.Context())
			r.URL.Path = "/"
		}
		fileServer.ServeHTTP(w, r)
	})
}
