package server

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"os"

	"github.com/Batu-Alp/Notewise/internal/listen"
)

// Listener makes spoken versions of notes.
type Listener interface {
	State(ctx context.Context, noteID int64) (listen.State, error)
	Start(ctx context.Context, noteID int64) (listen.State, error)
	Cancel(ctx context.Context, noteID int64) (listen.State, error)
	Forget(noteID int64)
}

var _ Listener = (*listen.Manager)(nil)

type listeningJSON struct {
	Status   listen.Status `json:"status"`
	Error    string        `json:"error"`
	Script   string        `json:"script"`
	AudioURL string        `json:"audio_url"`
}

func (s *server) getListening(w http.ResponseWriter, r *http.Request) error {
	return s.answerListening(w, r, http.StatusOK, s.Listen.State)
}

func (s *server) startListening(w http.ResponseWriter, r *http.Request) error {
	return s.answerListening(w, r, http.StatusAccepted, s.Listen.Start)
}

func (s *server) cancelListening(w http.ResponseWriter, r *http.Request) error {
	return s.answerListening(w, r, http.StatusAccepted, s.Listen.Cancel)
}

func (s *server) answerListening(w http.ResponseWriter, r *http.Request, status int, do func(context.Context, int64) (listen.State, error)) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	state, err := do(r.Context(), id)
	if err != nil {
		return err
	}
	out := listeningJSON{Status: state.Status, Error: state.Error, Script: state.Script}
	if state.Audio != "" {
		// The version makes the browser load an MP3 that was made again.
		out.AudioURL = fmt.Sprintf("/api/notes/%d/listening/audio?v=%d", id, state.AudioAt.UnixMilli())
	}
	writeJSON(w, status, out)
	return nil
}

func (s *server) listeningAudio(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	state, err := s.Listen.State(r.Context(), id)
	if err != nil {
		return err
	}
	if state.Audio == "" {
		return errNotFound("this note has no audio")
	}
	// Windows cannot replace or delete a file that is open, so it is not kept
	// open for as long as the browser plays it.
	data, err := os.ReadFile(state.Audio)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "audio/mpeg")
	w.Header().Set("Cache-Control", "private, no-cache")
	http.ServeContent(w, r, "", state.AudioAt, bytes.NewReader(data))
	return nil
}
