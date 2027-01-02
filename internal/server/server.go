// Package server is the HTTP API of docs/api.md.
package server

import (
	"context"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/Batu-Alp/Notewise/internal/jobs"
	"github.com/Batu-Alp/Notewise/internal/store"
)

const defaultMaxUploadBytes = 8 << 30

// Jobs changes the job queue.
type Jobs interface {
	Create(ctx context.Context, j store.NewJob) (store.Job, error)
	Cancel(ctx context.Context, id int64) (store.Job, error)
	Retry(ctx context.Context, id int64) (store.Job, error)
}

// Store is the part of the database that the server reads directly.
type Store interface {
	Jobs(ctx context.Context, limit int) ([]store.Job, error)
	Job(ctx context.Context, id int64) (store.Job, error)
	Notes(ctx context.Context) ([]store.Note, error)
	FullNotes(ctx context.Context) ([]store.Note, error)
	Note(ctx context.Context, id int64) (store.Note, error)
	PinNote(ctx context.Context, id int64, pinned bool) error
	DeleteNote(ctx context.Context, id int64) error
	Video(ctx context.Context, id string) (store.Video, error)
	Usage(ctx context.Context, now time.Time) (store.UsageSummary, error)
}

var (
	_ Jobs  = (*jobs.Manager)(nil)
	_ Store = (*store.Store)(nil)
)

// Settings are the values that the web interface shows.
type Settings struct {
	Language        string // default for new jobs
	Detail          string // default for new jobs
	Provider        string
	Model           string
	Ready           bool
	Problem         string // why jobs will fail when Ready is false
	MonthlyLimitUSD float64
}

// Options configures the server. Jobs, Store, Settings, UploadDir
// and Listen are required.
type Options struct {
	Jobs           Jobs
	Store          Store
	Settings       Settings
	UploadDir      string           // created when needed
	MaxUploadBytes int64            // 0 means 8 GiB
	Logger         *slog.Logger     // nil means slog.Default()
	Now            func() time.Time // nil means time.Now
	Web            http.Handler     // everything outside /api/; may be nil

	// FetchThumbnail downloads the picture of a YouTube video, which is then
	// kept in ThumbnailDir. Without it, videos have no pictures.
	FetchThumbnail func(ctx context.Context, videoID string) ([]byte, error)
	ThumbnailDir   string

	Export Exporter // nil means that notes cannot be exported
	Listen Listener // spoken versions of notes
}

type server struct {
	Options
	api *http.ServeMux
}

// New returns the handler for the API and the web interface.
func New(o Options) http.Handler {
	if o.MaxUploadBytes == 0 {
		o.MaxUploadBytes = defaultMaxUploadBytes
	}
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	s := &server{Options: o, api: http.NewServeMux()}

	for pattern, h := range map[string]handlerFunc{
		"GET /api/settings":                     s.settings,
		"GET /api/videos/{id}/thumbnail":        s.thumbnail,
		"GET /api/jobs":                         s.listJobs,
		"POST /api/jobs":                        s.createJob,
		"POST /api/jobs/file":                   s.uploadJob,
		"GET /api/jobs/{id}":                    s.getJob,
		"POST /api/jobs/{id}/cancel":            s.cancelJob,
		"POST /api/jobs/{id}/retry":             s.retryJob,
		"GET /api/notes":                        s.listNotes,
		"GET /api/notes/search":                 s.searchNotes,
		"GET /api/notes/{id}":                   s.getNote,
		"DELETE /api/notes/{id}":                s.deleteNote,
		"PUT /api/notes/{id}/pin":               s.pinNote(true),
		"DELETE /api/notes/{id}/pin":            s.pinNote(false),
		"POST /api/notes/{id}/export":           s.exportNote,
		"POST /api/notes/{id}/obsidian":         s.saveToObsidian,
		"GET /api/notes/{id}/listening":         s.getListening,
		"POST /api/notes/{id}/listening":        s.startListening,
		"POST /api/notes/{id}/listening/cancel": s.cancelListening,
		"GET /api/notes/{id}/listening/audio":   s.listeningAudio,
		"GET /api/usage":                        s.usage,
	} {
		s.api.Handle(pattern, s.handle(h))
	}

	origins := http.NewCrossOriginProtection()
	origins.SetDenyHandler(s.handle(func(http.ResponseWriter, *http.Request) error {
		return errForbidden("requests from other websites are not allowed")
	}))
	return s.protect(origins.Handler(http.HandlerFunc(s.route)))
}

// localHost matches the names under which a browser reaches this machine.
// Another name means that a website's domain was pointed at 127.0.0.1 to get
// around the browser's same-origin rule (DNS rebinding).
var localHost = regexp.MustCompile(`(?i)^(127\.0\.0\.1|localhost|\[::1\])(:[0-9]+)?$`)

const contentSecurityPolicy = "default-src 'self'; style-src 'self' 'unsafe-inline'; object-src 'none'; " +
	"base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

// protect adds the security headers and rejects unknown hosts.
func (s *server) protect(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		// Another website must not find out which videos have a picture here.
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		if isAPI(r) {
			h.Set("Cache-Control", "no-store")
		}
		if !localHost.MatchString(r.Host) {
			s.writeError(w, r, errForbidden("open Notewise as http://127.0.0.1 or http://localhost"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isAPI(r *http.Request) bool {
	return r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/")
}

func (s *server) route(w http.ResponseWriter, r *http.Request) {
	if !isAPI(r) && s.Web != nil {
		s.Web.ServeHTTP(w, r)
		return
	}
	h, pattern := s.api.Handler(r)
	if pattern != "" {
		s.api.ServeHTTP(w, r)
		return
	}
	// Nothing matched. The mux knows whether the path or only the method is
	// wrong, but answers in plain text.
	answer := discardBody{header: make(http.Header)}
	h.ServeHTTP(&answer, r)
	if answer.status == http.StatusMethodNotAllowed {
		w.Header().Set("Allow", answer.header.Get("Allow"))
		s.writeError(w, r, &apiError{http.StatusMethodNotAllowed, "method_not_allowed", "this method is not allowed here"})
		return
	}
	s.writeError(w, r, errNotFound("there is nothing at this address"))
}

// discardBody keeps only the status and the headers of a response.
type discardBody struct {
	header http.Header
	status int
}

func (d *discardBody) Header() http.Header         { return d.header }
func (d *discardBody) Write(p []byte) (int, error) { return len(p), nil }
func (d *discardBody) WriteHeader(status int)      { d.status = status }
