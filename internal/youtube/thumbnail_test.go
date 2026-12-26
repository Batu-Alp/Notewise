package youtube

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestThumbnail(t *testing.T) {
	contentType := "image/jpeg"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/vi/yw85ehdVWYg/mqdefault.jpg" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.Write([]byte("picture"))
	}))
	defer server.Close()
	old := thumbnailBaseURL
	thumbnailBaseURL = server.URL
	defer func() { thumbnailBaseURL = old }()

	if data, err := Thumbnail(t.Context(), "yw85ehdVWYg"); err != nil || string(data) != "picture" {
		t.Errorf("got %q, %v", data, err)
	}
	for _, id := range []string{"aaaaaaaaaaa", "../../../etc", ""} {
		if _, err := Thumbnail(t.Context(), id); err == nil {
			t.Errorf("Thumbnail(%q): expected an error", id)
		}
	}
	contentType = "text/html"
	if _, err := Thumbnail(t.Context(), "yw85ehdVWYg"); err == nil {
		t.Error("expected an error for a page instead of a picture")
	}
}
