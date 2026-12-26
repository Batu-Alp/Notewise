package server

import (
	"context"
	"mime"
	"net/http"

	"github.com/Batu-Alp/Notewise/internal/export"
	"github.com/Batu-Alp/Notewise/internal/store"
)

// Exporter turns notes into other formats.
type Exporter interface {
	Formats() []export.Format
	File(ctx context.Context, n store.Note, format export.Format) ([]byte, error)
	ToObsidian(n store.Note) (string, error)
}

var _ Exporter = (*export.Exporter)(nil)

var exportTypes = map[export.Format]string{
	export.Word: "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	export.PDF:  "application/pdf",
}

func (s *server) exportFormats() []export.Format {
	if s.Export == nil {
		return []export.Format{}
	}
	return s.Export.Formats()
}

// exportNote is a POST, so that other websites cannot start the programs.
func (s *server) exportNote(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in struct {
		Format export.Format `json:"format"`
	}
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	contentType, known := exportTypes[in.Format]
	if !known {
		return errInvalid("unknown export format")
	}
	if s.Export == nil {
		return export.ErrUnavailable
	}
	note, err := s.Store.Note(r.Context(), id)
	if err != nil {
		return err
	}
	data, err := s.Export.File(r.Context(), note, in.Format)
	if err != nil {
		return err
	}
	name := export.BaseName(note) + "." + string(in.Format)
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	_, _ = w.Write(data)
	return nil
}

func (s *server) saveToObsidian(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if s.Export == nil {
		return export.ErrUnavailable
	}
	note, err := s.Store.Note(r.Context(), id)
	if err != nil {
		return err
	}
	path, err := s.Export.ToObsidian(note)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": path})
	return nil
}
