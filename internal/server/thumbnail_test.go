package server

import (
	"context"
	"errors"
	"testing"

	"github.com/Batu-Alp/Notewise/internal/store"
)

func TestThumbnail(t *testing.T) {
	e := newEnv(t)
	e.store.AddNote(store.Note{ID: 1, Video: store.Video{ID: "yw85ehdVWYg", Source: store.YouTube}})
	e.store.AddNote(store.Note{ID: 2, Video: store.Video{ID: "file-71e3335ccc83c5f8", Source: store.File}})
	e.options.ThumbnailDir = t.TempDir()
	calls := 0
	fail := true
	e.options.FetchThumbnail = func(_ context.Context, id string) ([]byte, error) {
		calls++
		if fail {
			return nil, errors.New("offline")
		}
		return []byte("picture of " + id), nil
	}

	const path = "/api/videos/yw85ehdVWYg/thumbnail"
	if w := e.do("GET", path, ""); w.Code != 404 {
		t.Errorf("failed download: got %d", w.Code)
	}
	fail = false
	for range 2 {
		w := e.do("GET", path, "")
		if w.Code != 200 || w.Body.String() != "picture of yw85ehdVWYg" || w.Header().Get("Content-Type") != "image/jpeg" ||
			w.Header().Get("Cache-Control") != "private, max-age=604800" || w.Header().Get("Cross-Origin-Resource-Policy") != "same-origin" {
			t.Errorf("got %d %q %v", w.Code, w.Body, w.Header())
		}
	}
	if calls != 2 {
		t.Errorf("downloaded %d times, want one failure and one success", calls)
	}
	// Neither a file nor a video without notes may cause a download.
	for _, id := range []string{"file-71e3335ccc83c5f8", "aaaaaaaaaaa"} {
		if w := e.do("GET", "/api/videos/"+id+"/thumbnail", ""); w.Code != 404 {
			t.Errorf("%s: got %d", id, w.Code)
		}
	}
	if calls != 2 {
		t.Error("downloaded a picture for an unknown video or a file")
	}
}
