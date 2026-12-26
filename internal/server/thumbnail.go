package server

import (
	"encoding/hex"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"

	"github.com/Batu-Alp/Notewise/internal/store"
)

// thumbnail sends the preview picture of a known YouTube video. It is
// downloaded once, so the browser never has to contact YouTube for it.
func (s *server) thumbnail(w http.ResponseWriter, r *http.Request) error {
	video, err := s.Store.Video(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	if video.Source != store.YouTube || s.FetchThumbnail == nil {
		return errNotFound("this video has no picture")
	}
	// IDs can differ only in case, which Windows file names do not.
	path := filepath.Join(s.ThumbnailDir, hex.EncodeToString([]byte(video.ID))+".jpg")
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		data, err = s.FetchThumbnail(r.Context(), video.ID)
		if err != nil {
			s.Logger.Warn("no thumbnail", "video", video.ID, "error", err)
			return errNotFound("the picture is not available")
		}
		if err := saveFile(path, data); err != nil {
			s.Logger.Warn("cannot save a thumbnail", "error", err)
		}
	}
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, max-age=604800")
	_, _ = w.Write(data)
	return nil
}

// saveFile writes in one step, so that no half picture is ever read.
func saveFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(dir, "new-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name()) // fails after the rename, as it should
	_, err = temp.Write(data)
	if err := errors.Join(err, temp.Close()); err != nil {
		return err
	}
	return os.Rename(temp.Name(), path)
}
