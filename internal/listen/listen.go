// Package listen makes the spoken version of notes in the background: first a
// script by the model, then an MP3 by a computer voice.
package listen

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime/debug"
	"sync"
	"time"

	"github.com/Batu-Alp/Notewise/internal/store"
)

// Status is what happens to the spoken version of a note.
type Status string

const (
	None     Status = "none" // nothing, or only a script whose audio is missing
	Queued   Status = "queued"
	Writing  Status = "writing"
	Speaking Status = "speaking"
	Done     Status = "done" // only a script if there is no voice for the language
	Failed   Status = "failed"
)

// State describes the spoken version of a note.
type State struct {
	Status  Status
	Error   string // for Failed
	Script  string
	Audio   string    // path of the MP3; empty when there is none
	AudioAt time.Time // when the MP3 was made
}

// Store is the part of the database that the manager needs.
type Store interface {
	Note(ctx context.Context, id int64) (store.Note, error)
	Listening(ctx context.Context, noteID int64) (store.Listening, error)
	SaveListening(ctx context.Context, l store.Listening) error
}

// Voice reads a text aloud into an MP3.
type Voice interface {
	Speaks(language string) bool
	Speak(ctx context.Context, text, language, title, out string) error
}

// WriteFunc asks the model for the script of a note.
type WriteFunc func(ctx context.Context, n store.Note) (store.Listening, error)

const saveTimeout = 10 * time.Second

// Manager works on one note at a time. The work is only kept in memory: after
// a restart the user starts it again, and a saved script is not paid for twice.
type Manager struct {
	store    Store
	voice    Voice
	write    WriteFunc
	audioDir string
	log      *slog.Logger

	ctx  context.Context
	stop context.CancelFunc
	turn chan struct{}
	wg   sync.WaitGroup

	mu     sync.Mutex
	closed bool
	work   map[int64]*work // by note; failed work stays until the next try
}

type work struct {
	status    Status
	err       string
	cancel    context.CancelFunc
	forgotten bool // the note was deleted
}

func (w *work) active() bool { return w != nil && w.status != Failed }

// New returns a manager that keeps the MP3 files in audioDir.
func New(s Store, v Voice, write WriteFunc, audioDir string, log *slog.Logger) *Manager {
	ctx, stop := context.WithCancel(context.Background())
	return &Manager{
		store: s, voice: v, write: write, audioDir: audioDir, log: log,
		ctx: ctx, stop: stop, turn: make(chan struct{}, 1), work: map[int64]*work{},
	}
}

// Close stops all work and waits for its end.
func (m *Manager) Close() {
	m.mu.Lock()
	m.closed = true
	m.mu.Unlock()
	m.stop()
	m.wg.Wait()
}

// State returns store.ErrNotFound if the note does not exist.
func (m *Manager) State(ctx context.Context, noteID int64) (State, error) {
	// Read this first: work that ends in the meantime has saved its results.
	m.mu.Lock()
	var current work
	if w := m.work[noteID]; w != nil {
		current = *w
	}
	m.mu.Unlock()

	note, err := m.store.Note(ctx, noteID)
	if err != nil {
		return State{}, err
	}
	state := State{Status: None}
	script, err := m.store.Listening(ctx, noteID)
	switch {
	case errors.Is(err, store.ErrNotFound):
	case err != nil:
		return State{}, err
	default:
		state.Script = script.Script
		info, err := os.Stat(m.audioPath(noteID))
		if err == nil {
			state.Audio, state.AudioAt = m.audioPath(noteID), info.ModTime()
		} else if !errors.Is(err, fs.ErrNotExist) {
			return State{}, err
		}
		if state.Audio != "" || !m.voice.Speaks(note.Language) {
			state.Status = Done
		}
	}
	if current.status != "" {
		state.Status, state.Error = current.status, current.err
	}
	return state, nil
}

func (m *Manager) audioPath(noteID int64) string {
	return filepath.Join(m.audioDir, fmt.Sprintf("%d.mp3", noteID))
}

// Start makes the script if there is none, and the MP3 also if there is one, so
// that a changed pronunciation list can be used. It does nothing for a note
// that is being worked on.
func (m *Manager) Start(ctx context.Context, noteID int64) (State, error) {
	note, err := m.store.Note(ctx, noteID)
	if err != nil {
		return State{}, err
	}
	m.mu.Lock()
	if !m.closed && !m.work[noteID].active() {
		workCtx, cancel := context.WithCancel(m.ctx)
		w := &work{status: Queued, cancel: cancel}
		m.work[noteID] = w
		m.wg.Go(func() { m.run(workCtx, w, note) })
	}
	m.mu.Unlock()
	return m.State(ctx, noteID)
}

// Cancel stops the work on a note, or returns store.ErrState if there is none.
// The state changes a moment later.
func (m *Manager) Cancel(ctx context.Context, noteID int64) (State, error) {
	m.mu.Lock()
	w := m.work[noteID]
	if w.active() {
		w.cancel()
	}
	m.mu.Unlock()
	state, err := m.State(ctx, noteID)
	if err == nil && !w.active() {
		err = store.ErrState
	}
	return state, err
}

// Forget stops the work on a deleted note and removes its MP3.
func (m *Manager) Forget(noteID int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if w := m.work[noteID]; w.active() {
		w.forgotten = true
		w.cancel()
		return // its end removes the file
	}
	delete(m.work, noteID)
	m.removeAudio(noteID)
}

func (m *Manager) removeAudio(noteID int64) {
	if err := os.Remove(m.audioPath(noteID)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		m.log.Warn("cannot delete audio", "error", err)
	}
}

func (m *Manager) run(ctx context.Context, w *work, note store.Note) {
	err := m.make(ctx, w, note)
	cancelled := ctx.Err() != nil
	w.cancel()

	m.mu.Lock()
	defer m.mu.Unlock()
	switch {
	case w.forgotten:
		delete(m.work, note.ID)
		m.removeAudio(note.ID)
	case err == nil || cancelled:
		delete(m.work, note.ID)
	default:
		m.log.Warn("listening failed", "note", note.ID, "error", err)
		w.status, w.err = Failed, err.Error()
	}
}

func (m *Manager) make(ctx context.Context, w *work, note store.Note) (err error) {
	defer func() {
		if v := recover(); v != nil {
			m.log.Error("listening panicked", "note", note.ID, "panic", v, "stack", string(debug.Stack()))
			err = errors.New("it stopped because of a bug: see the server log")
		}
	}()
	select {
	case m.turn <- struct{}{}:
		defer func() { <-m.turn }()
	case <-ctx.Done():
		return ctx.Err()
	}

	script, err := m.store.Listening(ctx, note.ID)
	if errors.Is(err, store.ErrNotFound) {
		m.setStatus(w, Writing)
		script, err = m.newScript(ctx, note)
	}
	if err != nil || !m.voice.Speaks(note.Language) {
		return err
	}
	m.setStatus(w, Speaking)
	return m.voice.Speak(ctx, script.Script, note.Language, note.Video.Title, m.audioPath(note.ID))
}

// newScript saves the script even after a late cancel: it has been paid for.
func (m *Manager) newScript(ctx context.Context, note store.Note) (store.Listening, error) {
	script, err := m.write(ctx, note)
	if err != nil {
		return store.Listening{}, err
	}
	script.NoteID = note.ID
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), saveTimeout)
	defer cancel()
	return script, m.store.SaveListening(ctx, script)
}

func (m *Manager) setStatus(w *work, status Status) {
	m.mu.Lock()
	defer m.mu.Unlock()
	w.status = status
}
