// Package jobstest has an in-memory store for the tests of the job queue and
// the HTTP API.
package jobstest

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/Batu-Alp/Notewise/internal/store"
	"github.com/Batu-Alp/Notewise/internal/transcript"
)

// Store behaves as the comments of store.Store describe. The zero value is
// empty and ready to use.
type Store struct {
	// Fail, if set before use, can return an error for a call. It gets the
	// method's name.
	Fail func(method string) error

	mu          sync.Mutex
	jobs        []*row // by ID
	notes       []store.Note
	transcripts map[string]*transcript.Transcript
	usage       store.UsageSummary
	usageTime   time.Time
	lastPlace   int
	progress    []Progress
}

type row struct {
	store.Job
	place int // in the queue
}

// Progress is one saved progress report. Percent is -1 when unknown.
type Progress struct {
	Stage   store.Stage
	Percent int
}

// lock starts a call. An ended context fails it, as in a real database.
func (s *Store) lock(ctx context.Context, method string) error {
	s.mu.Lock()
	err := ctx.Err()
	if err == nil && s.Fail != nil {
		err = s.Fail(method)
	}
	if err != nil {
		s.mu.Unlock()
	}
	return err
}

func (s *Store) row(id int64) (*row, error) {
	if id < 1 || id > int64(len(s.jobs)) {
		return nil, store.ErrNotFound
	}
	return s.jobs[id-1], nil
}

func (s *Store) isActive(j store.NewJob) bool {
	return slices.ContainsFunc(s.jobs, func(r *row) bool {
		return (r.Status == store.Queued || r.Status == store.Running) &&
			r.VideoID == j.VideoID && r.Language == j.Language && r.Detail == j.Detail
	})
}

func (s *Store) nextPlace() int {
	s.lastPlace++
	return s.lastPlace
}

func now() *time.Time {
	t := time.Now()
	return &t
}

func clone[T any](p *T) *T {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func (s *Store) CreateJob(ctx context.Context, j store.NewJob) (store.Job, error) {
	if err := s.lock(ctx, "CreateJob"); err != nil {
		return store.Job{}, err
	}
	defer s.mu.Unlock()
	if s.isActive(j) {
		return store.Job{}, store.ErrDuplicate
	}
	r := &row{place: s.nextPlace(), Job: store.Job{
		ID: int64(len(s.jobs) + 1), NewJob: j, Status: store.Queued, CreatedAt: *now(),
	}}
	s.jobs = append(s.jobs, r)
	return r.Job, nil
}

func (s *Store) Jobs(ctx context.Context, limit int) ([]store.Job, error) {
	if err := s.lock(ctx, "Jobs"); err != nil {
		return nil, err
	}
	defer s.mu.Unlock()
	var list []store.Job
	for _, r := range slices.Backward(s.jobs) {
		if len(list) == limit {
			break
		}
		list = append(list, r.Job)
	}
	return list, nil
}

func (s *Store) Job(ctx context.Context, id int64) (store.Job, error) {
	if err := s.lock(ctx, "Job"); err != nil {
		return store.Job{}, err
	}
	defer s.mu.Unlock()
	r, err := s.row(id)
	if err != nil {
		return store.Job{}, err
	}
	return r.Job, nil
}

func (s *Store) ClaimNextJob(ctx context.Context) (store.Job, error) {
	if err := s.lock(ctx, "ClaimNextJob"); err != nil {
		return store.Job{}, err
	}
	defer s.mu.Unlock()
	var next *row
	for _, r := range s.jobs {
		if r.Status == store.Queued && (next == nil || r.place < next.place) {
			next = r
		}
	}
	if next == nil {
		return store.Job{}, store.ErrNotFound
	}
	next.Status, next.StartedAt = store.Running, now()
	return next.Job, nil
}

func (s *Store) SetJobProgress(ctx context.Context, id int64, stage store.Stage, percent *int) error {
	if err := s.lock(ctx, "SetJobProgress"); err != nil {
		return err
	}
	defer s.mu.Unlock()
	r, err := s.row(id)
	if err != nil || r.Status != store.Running {
		return store.ErrState
	}
	r.Stage, r.Percent = stage, clone(percent)
	p := Progress{stage, -1}
	if percent != nil {
		p.Percent = *percent
	}
	s.progress = append(s.progress, p)
	return nil
}

func (s *Store) FinishJob(ctx context.Context, id int64, status store.JobStatus, noteID *int64, message string) error {
	if err := s.lock(ctx, "FinishJob"); err != nil {
		return err
	}
	defer s.mu.Unlock()
	r, err := s.row(id)
	if err != nil || r.Status != store.Running {
		return store.ErrState
	}
	r.end(status)
	r.NoteID, r.Error = clone(noteID), message
	return nil
}

func (r *row) end(status store.JobStatus) {
	r.Status, r.Stage, r.Percent, r.FinishedAt = status, "", nil, now()
}

func (s *Store) CancelQueuedJob(ctx context.Context, id int64) error {
	if err := s.lock(ctx, "CancelQueuedJob"); err != nil {
		return err
	}
	defer s.mu.Unlock()
	r, err := s.row(id)
	if err != nil || r.Status != store.Queued {
		return store.ErrState
	}
	r.end(store.Cancelled)
	return nil
}

func (s *Store) RetryJob(ctx context.Context, id int64) error {
	if err := s.lock(ctx, "RetryJob"); err != nil {
		return err
	}
	defer s.mu.Unlock()
	r, err := s.row(id)
	if err != nil {
		return store.ErrState
	}
	switch r.Status {
	case store.Failed, store.Cancelled, store.Interrupted:
	default:
		return store.ErrState
	}
	if s.isActive(r.NewJob) {
		return store.ErrDuplicate
	}
	r.Status, r.place = store.Queued, s.nextPlace()
	r.Error, r.NoteID, r.StartedAt, r.FinishedAt = "", nil, nil, nil
	return nil
}

func (s *Store) InterruptRunningJobs(ctx context.Context) error {
	if err := s.lock(ctx, "InterruptRunningJobs"); err != nil {
		return err
	}
	defer s.mu.Unlock()
	for _, r := range s.jobs {
		if r.Status == store.Running {
			r.end(store.Interrupted)
		}
	}
	return nil
}

func (s *Store) LoadTranscript(ctx context.Context, videoID string) (*transcript.Transcript, error) {
	if err := s.lock(ctx, "LoadTranscript"); err != nil {
		return nil, err
	}
	defer s.mu.Unlock()
	return s.transcripts[videoID], nil
}

func (s *Store) Notes(ctx context.Context) ([]store.Note, error) {
	list, err := s.FullNotes(ctx)
	for i := range list {
		list[i].Markdown = ""
	}
	return list, err
}

func (s *Store) FullNotes(ctx context.Context) ([]store.Note, error) {
	if err := s.lock(ctx, "Notes"); err != nil {
		return nil, err
	}
	defer s.mu.Unlock()
	var pinned, list []store.Note
	for _, n := range slices.Backward(s.notes) {
		if n.Pinned {
			pinned = append(pinned, n)
		}
		if !n.Pinned {
			list = append(list, n)
		}
	}
	return append(pinned, list...), nil
}

func (s *Store) PinNote(ctx context.Context, id int64, pinned bool) error {
	if err := s.lock(ctx, "PinNote"); err != nil {
		return err
	}
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.notes, func(n store.Note) bool { return n.ID == id })
	if i < 0 {
		return store.ErrNotFound
	}
	s.notes[i].Pinned = pinned
	return nil
}

func (s *Store) Note(ctx context.Context, id int64) (store.Note, error) {
	if err := s.lock(ctx, "Note"); err != nil {
		return store.Note{}, err
	}
	defer s.mu.Unlock()
	for _, n := range s.notes {
		if n.ID == id {
			return n, nil
		}
	}
	return store.Note{}, store.ErrNotFound
}

// Video finds the videos of the added notes.
func (s *Store) Video(ctx context.Context, id string) (store.Video, error) {
	if err := s.lock(ctx, "Video"); err != nil {
		return store.Video{}, err
	}
	defer s.mu.Unlock()
	for _, n := range s.notes {
		if n.Video.ID == id {
			return n.Video, nil
		}
	}
	return store.Video{}, store.ErrNotFound
}

func (s *Store) DeleteNote(ctx context.Context, id int64) error {
	if err := s.lock(ctx, "DeleteNote"); err != nil {
		return err
	}
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.notes, func(n store.Note) bool { return n.ID == id })
	if i < 0 {
		return store.ErrNotFound
	}
	s.notes = slices.Delete(s.notes, i, i+1)
	for _, r := range s.jobs {
		if r.NoteID != nil && *r.NoteID == id {
			r.NoteID = nil
		}
	}
	return nil
}

func (s *Store) Usage(ctx context.Context, now time.Time) (store.UsageSummary, error) {
	if err := s.lock(ctx, "Usage"); err != nil {
		return store.UsageSummary{}, err
	}
	defer s.mu.Unlock()
	s.usageTime = now
	return s.usage, nil
}

// AddJob adds a job in any state and returns its ID.
func (s *Store) AddJob(j store.Job) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	j.ID = int64(len(s.jobs) + 1)
	s.jobs = append(s.jobs, &row{Job: j, place: s.nextPlace()})
	return j.ID
}

// AddNote adds a note, whose ID must be set.
func (s *Store) AddNote(n store.Note) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.notes = append(s.notes, n)
}

// AddTranscript saves a transcript.
func (s *Store) AddTranscript(t *transcript.Transcript) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.transcripts == nil {
		s.transcripts = make(map[string]*transcript.Transcript)
	}
	s.transcripts[t.VideoID] = t
}

// SetUsage sets the answer of Usage.
func (s *Store) SetUsage(u store.UsageSummary) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.usage = u
}

// UsageTime returns the time that Usage was last called with.
func (s *Store) UsageTime() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.usageTime
}

// Progress returns every progress report that was saved.
func (s *Store) Progress() []Progress {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.progress)
}
