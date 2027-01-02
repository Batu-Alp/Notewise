package server

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Batu-Alp/Notewise/internal/export"
	"github.com/Batu-Alp/Notewise/internal/notes"
	"github.com/Batu-Alp/Notewise/internal/search"
	"github.com/Batu-Alp/Notewise/internal/store"
	"github.com/Batu-Alp/Notewise/internal/youtube"
)

const (
	maxJSONBytes  = 64 << 10
	maxListedJobs = 100
	maxQueryBytes = 1000
)

type jobJSON struct {
	ID         int64             `json:"id"`
	Source     store.VideoSource `json:"source"`
	Input      string            `json:"input"`
	VideoID    string            `json:"video_id"`
	Title      string            `json:"title"`
	Language   string            `json:"language"`
	Detail     string            `json:"detail"`
	Status     store.JobStatus   `json:"status"`
	Stage      store.Stage       `json:"stage"`
	Percent    *int              `json:"percent"`
	Error      string            `json:"error"`
	NoteID     *int64            `json:"note_id"`
	CreatedAt  time.Time         `json:"created_at"`
	StartedAt  *time.Time        `json:"started_at"`
	FinishedAt *time.Time        `json:"finished_at"`
}

func newJobJSON(j store.Job) jobJSON {
	out := jobJSON{
		ID: j.ID, Source: j.Source, Input: j.Input, VideoID: j.VideoID, Title: j.Title,
		Language: j.Language, Detail: j.Detail, Status: j.Status, Error: j.Error, NoteID: j.NoteID,
		CreatedAt: j.CreatedAt.UTC(), StartedAt: utc(j.StartedAt), FinishedAt: utc(j.FinishedAt),
	}
	if j.Status == store.Running {
		out.Stage = j.Stage
		if j.Stage == store.StageTranscribing {
			out.Percent = j.Percent
		}
	}
	return out
}

func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

type noteJSON struct {
	ID           int64             `json:"id"`
	VideoID      string            `json:"video_id"`
	Source       store.VideoSource `json:"source"`
	URL          string            `json:"url"`
	Title        string            `json:"title"`
	Channel      string            `json:"channel"`
	Duration     float64           `json:"duration"`
	Language     string            `json:"language"`
	Detail       string            `json:"detail"`
	Transcript   string            `json:"transcript"`
	Model        string            `json:"model"`
	InputTokens  int64             `json:"input_tokens"`
	OutputTokens int64             `json:"output_tokens"`
	CostUSD      float64           `json:"cost_usd"`
	Path         string            `json:"path"`
	Pinned       bool              `json:"pinned"`
	CreatedAt    time.Time         `json:"created_at"`
}

func newNoteJSON(n store.Note) noteJSON {
	url := ""
	if n.Video.Source == store.YouTube {
		url = youtube.WatchURL(n.Video.ID)
	}
	return noteJSON{
		ID: n.ID, VideoID: n.Video.ID, Source: n.Video.Source, URL: url,
		Title: n.Video.Title, Channel: n.Video.Channel, Duration: n.Video.Duration,
		Language: n.Language, Detail: n.Detail, Transcript: string(n.Transcript), Model: n.Model,
		InputTokens: n.InputTokens, OutputTokens: n.OutputTokens, CostUSD: n.CostUSD,
		Path: n.Path, Pinned: n.Pinned, CreatedAt: n.CreatedAt.UTC(),
	}
}

func (s *server) settings(w http.ResponseWriter, r *http.Request) error {
	writeJSON(w, http.StatusOK, struct {
		Language string          `json:"language"`
		Detail   string          `json:"detail"`
		Details  []notes.Detail  `json:"details"`
		Provider string          `json:"provider"`
		Model    string          `json:"model"`
		Ready    bool            `json:"ready"`
		Problem  string          `json:"problem"`
		Exports  []export.Format `json:"exports"`
	}{
		s.Settings.Language, s.Settings.Detail, []notes.Detail{notes.Short, notes.Normal, notes.Detailed},
		s.Settings.Provider, s.Settings.Model, s.Settings.Ready, s.Settings.Problem,
		s.exportFormats(),
	})
	return nil
}

func (s *server) listJobs(w http.ResponseWriter, r *http.Request) error {
	list, err := s.Store.Jobs(r.Context(), maxListedJobs)
	if err != nil {
		return err
	}
	out := make([]jobJSON, 0, len(list))
	for _, j := range list {
		out = append(out, newJobJSON(j))
	}
	writeJSON(w, http.StatusOK, map[string][]jobJSON{"jobs": out})
	return nil
}

func (s *server) getJob(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	job, err := s.Store.Job(r.Context(), id)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, newJobJSON(job))
	return nil
}

func (s *server) createJob(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		URL      string `json:"url"`
		Language string `json:"language"`
		Detail   string `json:"detail"`
	}
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	videoID, err := youtube.ParseLink(in.URL)
	if err != nil {
		return &apiError{http.StatusBadRequest, "invalid_link", "this is not a YouTube video link"}
	}
	job := store.NewJob{VideoID: videoID, Source: store.YouTube, Input: strings.TrimSpace(in.URL)}
	if job.Language, job.Detail, err = s.noteOptions(in.Language, in.Detail); err != nil {
		return err
	}
	return s.create(w, r, job)
}

func (s *server) create(w http.ResponseWriter, r *http.Request, j store.NewJob) error {
	job, err := s.Jobs.Create(r.Context(), j)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, newJobJSON(job))
	return nil
}

// noteOptions checks the options of a new job. Empty ones get the defaults.
func (s *server) noteOptions(language, detail string) (string, string, error) {
	if language == "" {
		language = s.Settings.Language
	}
	if detail == "" {
		detail = s.Settings.Detail
	}
	language, err := notes.ParseLanguage(language)
	if err != nil {
		return "", "", errInvalid(err.Error())
	}
	d, err := notes.ParseDetail(detail)
	if err != nil {
		return "", "", errInvalid(err.Error())
	}
	return language, string(d), nil
}

func (s *server) cancelJob(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	job, err := s.Jobs.Cancel(r.Context(), id)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusAccepted, newJobJSON(job))
	return nil
}

func (s *server) retryJob(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	job, err := s.Jobs.Retry(r.Context(), id)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusAccepted, newJobJSON(job))
	return nil
}

func (s *server) listNotes(w http.ResponseWriter, r *http.Request) error {
	list, err := s.Store.Notes(r.Context())
	if err != nil {
		return err
	}
	out := make([]noteJSON, 0, len(list))
	for _, n := range list {
		out = append(out, newNoteJSON(n))
	}
	writeJSON(w, http.StatusOK, map[string][]noteJSON{"notes": out})
	return nil
}

type matchJSON struct {
	ID      int64  `json:"id"`
	Excerpt string `json:"excerpt"`
}

func (s *server) searchNotes(w http.ResponseWriter, r *http.Request) error {
	text := r.URL.Query().Get("q")
	query := search.Parse(text)
	if len(query) == 0 || len(text) > maxQueryBytes {
		return errInvalid("q must have at least one word and at most 1000 bytes")
	}
	list, err := s.Store.FullNotes(r.Context())
	if err != nil {
		return err
	}
	out := []matchJSON{}
	for _, n := range list {
		if excerpt, ok := query.Match(n.Video.Title+" "+n.Video.Channel, n.Markdown); ok {
			out = append(out, matchJSON{n.ID, excerpt})
		}
	}
	writeJSON(w, http.StatusOK, map[string][]matchJSON{"matches": out})
	return nil
}

func (s *server) getNote(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	note, err := s.Store.Note(r.Context(), id)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, struct {
		noteJSON
		Markdown string `json:"markdown"`
	}{newNoteJSON(note), note.Markdown})
	return nil
}

func (s *server) pinNote(pinned bool) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := pathID(r)
		if err != nil {
			return err
		}
		if err := s.Store.PinNote(r.Context(), id, pinned); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
}

func (s *server) deleteNote(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.Store.DeleteNote(r.Context(), id); err != nil {
		return err
	}
	s.Listen.Forget(id)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *server) usage(w http.ResponseWriter, r *http.Request) error {
	now := s.Now().Local()
	u, err := s.Store.Usage(r.Context(), now)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, struct {
		Month        string  `json:"month"`
		Calls        int64   `json:"calls"`
		InputTokens  int64   `json:"input_tokens"`
		OutputTokens int64   `json:"output_tokens"`
		CostUSD      float64 `json:"cost_usd"`
		LimitUSD     float64 `json:"limit_usd"`
	}{now.Format("2006-01"), u.Calls, u.InputTokens, u.OutputTokens, u.CostUSD, s.Settings.MonthlyLimitUSD})
	return nil
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, store.ErrNotFound
	}
	return id, nil
}

// readJSON reads a body with exactly one JSON value and no unknown fields.
func readJSON(w http.ResponseWriter, r *http.Request, v any) error {
	if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
		return errMediaType("application/json")
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSONBytes))
	dec.DisallowUnknownFields()
	err := dec.Decode(v)
	if err == nil {
		if _, err = dec.Token(); err == io.EOF {
			return nil
		}
	}
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		return errTooLarge("the request is too large")
	}
	return errInvalid("the request must be one JSON object with only the documented fields")
}
