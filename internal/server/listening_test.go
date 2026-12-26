package server

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Batu-Alp/Notewise/internal/listen"
	"github.com/Batu-Alp/Notewise/internal/store"
)

// fakeListener knows only note 3.
type fakeListener struct {
	state     listen.State
	calls     []string
	forgotten int64
}

func (f *fakeListener) answer(call string, id int64) (listen.State, error) {
	f.calls = append(f.calls, call)
	if id != 3 {
		return listen.State{}, store.ErrNotFound
	}
	return f.state, nil
}

func (f *fakeListener) State(_ context.Context, id int64) (listen.State, error) {
	return f.answer("state", id)
}
func (f *fakeListener) Start(_ context.Context, id int64) (listen.State, error) {
	return f.answer("start", id)
}
func (f *fakeListener) Cancel(_ context.Context, id int64) (listen.State, error) {
	if id == 3 {
		return listen.State{}, store.ErrState
	}
	return f.answer("cancel", id)
}
func (f *fakeListener) Forget(id int64) { f.forgotten = id }

func TestListening(t *testing.T) {
	e := newEnv(t)
	path := filepath.Join(t.TempDir(), "a.mp3")
	if err := os.WriteFile(path, []byte("0123456789"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := &fakeListener{state: listen.State{Status: listen.Done, Script: "metin", Audio: path, AudioAt: time.UnixMilli(1798275780000)}}
	e.options.Listen = f

	got := wantOK(t, e.do("POST", "/api/notes/3/listening", ""), 202)
	want := documented(t, "audio_url")
	wantKeys(t, got, want)
	if got["audio_url"] != want["audio_url"] || got["script"] != "metin" || f.calls[0] != "start" {
		t.Errorf("got %v after %v", got, f.calls)
	}
	wantOK(t, e.do("GET", "/api/notes/3/listening", ""), 200)
	wantError(t, e.do("GET", "/api/notes/4/listening", ""), 404, "not_found")
	wantError(t, e.do("POST", "/api/notes/3/listening/cancel", ""), 409, "invalid_state")

	r := request("GET", "/api/notes/3/listening/audio?v=1", "")
	r.Header.Set("Range", "bytes=2-4")
	if w := e.serve(r); w.Code != 206 || w.Body.String() != "234" || w.Header().Get("Content-Type") != "audio/mpeg" {
		t.Errorf("audio: got %d %q %v", w.Code, w.Body, w.Header())
	}
	f.state.Audio = ""
	wantError(t, e.do("GET", "/api/notes/3/listening/audio", ""), 404, "not_found")
}

func TestDeleteNoteForgetsItsAudio(t *testing.T) {
	e := newEnv(t)
	f := &fakeListener{}
	e.options.Listen = f
	e.store.AddNote(store.Note{ID: 3})
	if w := e.do("DELETE", "/api/notes/3", ""); w.Code != 204 || f.forgotten != 3 {
		t.Errorf("got %d, forgot %d", w.Code, f.forgotten)
	}
}
