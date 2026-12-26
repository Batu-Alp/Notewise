// Package web contains the built web interface.
package web

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// dist is filled by "npm run build". Only .gitkeep is in the repository, so
// that the Go code also compiles without the build.
//
//go:embed all:dist
var dist embed.FS

// Handler serves the interface that was built into the program.
func Handler() http.Handler {
	files, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // the name is a valid constant
	}
	return handler(files)
}

// contentTypes does not depend on the Windows registry, where another program
// may have changed the type of .js. The browser would then refuse the script.
var contentTypes = map[string]string{
	".html": "text/html; charset=utf-8",
	".js":   "text/javascript; charset=utf-8",
	".css":  "text/css; charset=utf-8",
	".svg":  "image/svg+xml",
}

func handler(files fs.FS) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name == "" {
			name = "index.html"
			if _, err := fs.Stat(files, name); err != nil {
				http.Error(w, "This Notewise was built without its web interface. Run \"npm run build\" in web/ and build it again.", http.StatusNotFound)
				return
			}
		}
		contentType, known := contentTypes[path.Ext(name)]
		if info, err := fs.Stat(files, name); !known || err != nil || info.IsDir() {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", contentType)
		if strings.HasPrefix(name, "assets/") {
			// The names of these files change with their content.
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		http.ServeFileFS(w, r, files, name)
	})
}
