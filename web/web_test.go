package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func get(h http.Handler, method, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(method, path, nil))
	return w
}

func TestHandler(t *testing.T) {
	h := handler(fstest.MapFS{
		".gitkeep":         {},
		"index.html":       {Data: []byte("<p>app</p>")},
		"assets/app-1a.js": {Data: []byte("run()")},
	})
	for _, test := range []struct {
		method, path string
		status       int
		contentType  string
		cache        string
	}{
		{"GET", "/", 200, "text/html; charset=utf-8", "no-cache"},
		{"HEAD", "/", 200, "text/html; charset=utf-8", "no-cache"},
		{"GET", "/assets/app-1a.js", 200, "text/javascript; charset=utf-8", "public, max-age=31536000, immutable"},
		{"GET", "/assets/", 404, "", ""},
		{"GET", "/assets", 404, "", ""},
		{"GET", "/.gitkeep", 404, "", ""},
		{"GET", "/missing.js", 404, "", ""},
		{"GET", "/../web.go", 404, "", ""},
		{"POST", "/", 405, "", ""},
	} {
		w := get(h, test.method, test.path)
		if w.Code != test.status {
			t.Errorf("%s %s: got status %d, want %d", test.method, test.path, w.Code, test.status)
		}
		if test.status == 200 && (w.Header().Get("Content-Type") != test.contentType || w.Header().Get("Cache-Control") != test.cache) {
			t.Errorf("%s %s: got headers %v", test.method, test.path, w.Header())
		}
	}
}

func TestHandlerWithoutBuild(t *testing.T) {
	w := get(handler(fstest.MapFS{".gitkeep": {}}), "GET", "/")
	if w.Code != 404 || !strings.Contains(w.Body.String(), "npm run build") {
		t.Errorf("got %d %q", w.Code, w.Body)
	}
}
