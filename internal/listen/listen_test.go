package listen

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Batu-Alp/Notewise/internal/store"
)

type fakeVoice struct {
	started chan struct{} // if set, Speak reports here and waits for its cancel
	err     error
}

func (f *fakeVoice) Speaks(language string) bool { return language == "tr" }

func (f *fakeVoice) Speak(ctx context.Context, text, _, _, out string) error {
	if f.started != nil {
		f.started <- struct{}{}
		<-ctx.Done()
	}
	if f.err != nil {
		return f.err
	}
	return errors.Join(os.MkdirAll(filepath.Dir(out), 0o755), os.WriteFile(out, []byte(text), 0o600))
}

type env struct {
	*Manager
	db     *store.Store
	voice  *fakeVoice
	writes atomic.Int32
	fail   error
}

func newEnv(t *testing.T) *env {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "n.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	e := &env{db: db, voice: &fakeVoice{}}
	e.Manager = New(db, e.voice, func(context.Context, store.Note) (store.Listening, error) {
		e.writes.Add(1)
		return store.Listening{Script: "metin", Model: "m"}, e.fail
	}, filepath.Join(t.TempDir(), "audio"), slog.New(slog.DiscardHandler))
	t.Cleanup(e.Close)
	return e
}

func (e *env) note(t *testing.T, language string) int64 {
	t.Helper()
	if err := e.db.UpsertVideo(t.Context(), store.Video{ID: "a", Source: store.YouTube}); err != nil {
		t.Fatal(err)
	}
	id, err := e.db.CreateNote(t.Context(), store.Note{Video: store.Video{ID: "a"}, Model: "m", Language: language, Detail: "short", Markdown: "x", Path: language + ".md"})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *env) start(t *testing.T, id int64) {
	t.Helper()
	if _, err := e.Start(t.Context(), id); err != nil {
		t.Fatal(err)
	}
}

// ended waits until nothing works on the note.
func (e *env) ended(t *testing.T, id int64) State {
	t.Helper()
	for range 500 {
		state, err := e.State(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		switch state.Status {
		case None, Done, Failed:
			return state
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the work did not end")
	return State{}
}

func files(m *Manager) int {
	entries, _ := os.ReadDir(m.audioDir)
	return len(entries)
}

func TestMakeAndMakeAgain(t *testing.T) {
	e := newEnv(t)
	id := e.note(t, "tr")
	if got := e.ended(t, id); got != (State{Status: None}) {
		t.Errorf("before: %+v", got)
	}
	for range 2 {
		e.start(t, id)
		got := e.ended(t, id)
		if data, err := os.ReadFile(got.Audio); got.Status != Done || got.Script != "metin" || string(data) != "metin" {
			t.Errorf("got %+v, %q, %v", got, data, err)
		}
	}
	if n := e.writes.Load(); n != 1 {
		t.Errorf("the model was called %d times", n)
	}
	if err := e.db.DeleteNote(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	e.Forget(id)
	if files(e.Manager) != 0 {
		t.Error("the MP3 was not deleted")
	}
	if _, err := e.Start(t.Context(), id); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("start after delete: %v", err)
	}
}

func TestLanguageWithoutVoiceGetsText(t *testing.T) {
	e := newEnv(t)
	id := e.note(t, "de")
	e.start(t, id)
	if got := e.ended(t, id); got != (State{Status: Done, Script: "metin"}) {
		t.Errorf("got %+v", got)
	}
}

func TestFailureCanBeTriedAgain(t *testing.T) {
	e := newEnv(t)
	id := e.note(t, "tr")
	e.fail = errors.New("no key")
	e.start(t, id)
	if got := e.ended(t, id); got != (State{Status: Failed, Error: "no key"}) {
		t.Errorf("got %+v", got)
	}
	e.fail, e.voice.err = nil, errors.New("no piper")
	e.start(t, id)
	if got := e.ended(t, id); got.Status != Failed || got.Error != "no piper" || got.Script != "metin" {
		t.Errorf("got %+v", got)
	}
	e.voice.err = nil
	e.start(t, id)
	if got := e.ended(t, id); got.Status != Done || got.Error != "" || e.writes.Load() != 2 {
		t.Errorf("got %+v after %d model calls", got, e.writes.Load())
	}
}

func TestCancelKeepsTheScript(t *testing.T) {
	e := newEnv(t)
	id, second := e.note(t, "tr"), e.note(t, "tr")
	if _, err := e.Cancel(t.Context(), id); !errors.Is(err, store.ErrState) {
		t.Errorf("cancel without work: %v", err)
	}
	e.voice.started, e.voice.err = make(chan struct{}, 1), context.Canceled
	e.start(t, id)
	<-e.voice.started
	e.start(t, second)
	if got, _ := e.State(t.Context(), second); got.Status != Queued {
		t.Errorf("second note: %+v", got)
	}
	for _, i := range []int64{second, id} {
		if _, err := e.Cancel(t.Context(), i); err != nil {
			t.Fatal(err)
		}
	}
	if got := e.ended(t, id); got != (State{Status: None, Script: "metin"}) {
		t.Errorf("got %+v", got)
	}
	if got := e.ended(t, second); got != (State{Status: None}) {
		t.Errorf("second note: %+v", got)
	}
}

func TestDeleteAndCloseDuringWork(t *testing.T) {
	e := newEnv(t)
	id := e.note(t, "tr")
	e.voice.started = make(chan struct{}, 1) // it still writes the file after the cancel
	e.start(t, id)
	<-e.voice.started
	if err := e.db.DeleteNote(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	e.Forget(id)
	e.Close()
	if files(e.Manager) != 0 {
		t.Error("the MP3 was not deleted")
	}
	other := e.note(t, "tr")
	e.start(t, other)
	if got, _ := e.State(t.Context(), other); got.Status != None {
		t.Errorf("started after Close: %+v", got)
	}
}
