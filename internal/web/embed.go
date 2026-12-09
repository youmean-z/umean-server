package web

import (
	"embed"
	"io/fs"
	"net/http"
)

// Dist is the built admin SPA (Vite → dist/). A placeholder ships so go build works
// before the first frontend build; run `make web` to replace it.
//
//go:embed all:dist
var Dist embed.FS

// Handler serves the embedded SPA. Unknown paths fall through to index.html for client routing.
func Handler() http.Handler {
	sub, err := fs.Sub(Dist, "dist")
	if err != nil {
		panic(err)
	}
	fileServer := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Try the requested file; if missing, serve index.html (SPA).
		path := stringsTrimLeft(r.URL.Path)
		if path != "" {
			if f, err := sub.Open(path); err == nil {
				_ = f.Close()
				fileServer.ServeHTTP(w, r)
				return
			}
		}
		r.URL.Path = "/"
		fileServer.ServeHTTP(w, r)
	})
}

func stringsTrimLeft(p string) string {
	for len(p) > 0 && p[0] == '/' {
		p = p[1:]
	}
	return p
}
