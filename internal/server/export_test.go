package server

import (
	"context"
	"errors"
	"mime"
	"testing"

	"github.com/Batu-Alp/Notewise/internal/export"
	"github.com/Batu-Alp/Notewise/internal/store"
)

type fakeExporter struct{ err error }

func (f *fakeExporter) Formats() []export.Format {
	return []export.Format{export.Word, export.PDF, export.Obsidian}
}

func (f *fakeExporter) File(_ context.Context, n store.Note, format export.Format) ([]byte, error) {
	return []byte(string(format) + " of " + n.Markdown), f.err
}

func (f *fakeExporter) ToObsidian(n store.Note) (string, error) {
	return "vault/" + n.Markdown + ".md", f.err
}

func TestSaveToObsidian(t *testing.T) {
	e := newEnv(t)
	e.store.AddNote(store.Note{ID: 3, Markdown: "text"})
	if got := wantOK(t, e.do("POST", "/api/notes/3/obsidian", ""), 200); got["path"] != "vault/text.md" {
		t.Errorf("got %v", got)
	}
	wantError(t, e.do("POST", "/api/notes/4/obsidian", ""), 404, "not_found")
	r := request("POST", "/api/notes/3/obsidian", "")
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	wantError(t, e.serve(r), 403, "forbidden")
	e.options.Export = nil
	wantError(t, e.do("POST", "/api/notes/3/obsidian", ""), 409, "export_unavailable")
}

func TestExportNote(t *testing.T) {
	e := newEnv(t)
	e.store.AddNote(store.Note{ID: 3, Markdown: "text", Video: store.Video{Title: "Işık: hızı?"}})
	w := e.do("POST", "/api/notes/3/export", `{"format":"docx"}`)
	if w.Code != 200 || w.Body.String() != "docx of text" || w.Header().Get("Content-Type") != exportTypes[export.Word] {
		t.Errorf("got %d %q %v", w.Code, w.Body, w.Header())
	}
	_, params, err := mime.ParseMediaType(w.Header().Get("Content-Disposition"))
	if err != nil || params["filename"] != "Işık hızı.docx" {
		t.Errorf("filename = %q, %v", params["filename"], err)
	}

	wantError(t, e.do("POST", "/api/notes/3/export", `{"format":"exe"}`), 400, "invalid_request")
	wantError(t, e.do("POST", "/api/notes/4/export", `{"format":"docx"}`), 404, "not_found")
	e.options.Export = &fakeExporter{err: export.ErrUnavailable}
	wantError(t, e.do("POST", "/api/notes/3/export", `{"format":"docx"}`), 409, "export_unavailable")
	e.options.Export = &fakeExporter{err: errors.New("pandoc: secret path")}
	wantError(t, e.do("POST", "/api/notes/3/export", `{"format":"docx"}`), 500, "internal")
	e.options.Export = nil
	wantError(t, e.do("POST", "/api/notes/3/export", `{"format":"docx"}`), 409, "export_unavailable")
}
