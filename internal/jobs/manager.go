package jobs

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"runtime/debug"
	"sync"
	"time"

	"github.com/Batu-Alp/Notewise/internal/store"
	"github.com/Batu-Alp/Notewise/internal/transcript"
)

// ErrUploadMissing means that a job cannot be retried because its uploaded
// file was deleted and no transcript was saved.
var ErrUploadMissing = errors.New("the uploaded file is no longer available: upload it again")

// errCancelled is the cause of a job's context after the user cancelled it.
var errCancelled = errors.New("cancelled by the user")

const (
	pollInterval = 5 * time.Second // in case a wake-up is not enough, such as after a store error
	retryDelay   = 5 * time.Second // between attempts after a store error
	writeTimeout = 10 * time.Second

	// A stopping server cannot wait long for the database.
	stopAttempts = 5
	stopDelay    = 200 * time.Millisecond
)

// Store is the part of the database that the manager needs.
type Store interface {
	CreateJob(ctx context.Context, j store.NewJob) (store.Job, error)
	Job(ctx context.Context, id int64) (store.Job, error)
	Jobs(ctx context.Context, limit int) ([]store.Job, error)
	ClaimNextJob(ctx context.Context) (store.Job, error)
	SetJobProgress(ctx context.Context, id int64, stage store.Stage, percent *int) error
	FinishJob(ctx context.Context, id int64, status store.JobStatus, noteID *int64, message string) error
	CancelQueuedJob(ctx context.Context, id int64) error
	RetryJob(ctx context.Context, id int64) error
	InterruptRunningJobs(ctx context.Context) error
	LoadTranscript(ctx context.Context, videoID string) (*transcript.Transcript, error)
}

var _ Store = (*store.Store)(nil)

// Manager owns the job queue. Its methods are safe for concurrent use.
type Manager struct {
	store     Store
	processor Processor
	uploadDir string
	log       *slog.Logger
	wake      chan struct{}

	// mu makes each status change one step with what belongs to it: knowing
	// which job runs, and checking or deleting an upload.
	mu            sync.Mutex
	runningID     int64 // 0 when no job runs
	cancelRunning context.CancelCauseFunc
}

// New returns a manager. Uploaded files are expected in uploadDir, with names
// that start with UploadPrefix.
func New(s Store, p Processor, uploadDir string, log *slog.Logger) *Manager {
	return &Manager{store: s, processor: p, uploadDir: uploadDir, log: log, wake: make(chan struct{}, 1)}
}

// Create adds a job to the queue.
func (m *Manager) Create(ctx context.Context, j store.NewJob) (store.Job, error) {
	ctx, cancel := writeContext(ctx)
	defer cancel()
	job, err := m.store.CreateJob(ctx, j)
	if err != nil {
		return store.Job{}, err
	}
	m.wakeWorker()
	return job, nil
}

// Cancel stops a queued or running job, or returns store.ErrState. A running
// job is still running in the returned value. It ends a moment later, and as
// done if its note was already finished.
func (m *Manager) Cancel(ctx context.Context, id int64) (store.Job, error) {
	ctx, cancel := writeContext(ctx)
	defer cancel()
	m.mu.Lock()
	defer m.mu.Unlock()

	job, err := m.store.Job(ctx, id)
	if err != nil {
		return store.Job{}, err
	}
	if id == m.runningID {
		m.cancelRunning(errCancelled)
		return job, nil
	}
	if err := m.store.CancelQueuedJob(ctx, id); err != nil {
		return store.Job{}, err
	}
	m.removeUpload(job)
	return m.store.Job(ctx, id)
}

// Retry puts a failed, cancelled or interrupted job back into the queue. It
// returns store.ErrState for other jobs, store.ErrDuplicate when the same job
// is already waiting, and ErrUploadMissing when there is nothing to work on.
func (m *Manager) Retry(ctx context.Context, id int64) (store.Job, error) {
	ctx, cancel := writeContext(ctx)
	defer cancel()
	m.mu.Lock()
	defer m.mu.Unlock()

	job, err := m.store.Job(ctx, id)
	if err != nil {
		return store.Job{}, err
	}
	switch job.Status {
	case store.Failed, store.Cancelled, store.Interrupted:
	default:
		return store.Job{}, store.ErrState
	}
	if job.Source == store.File {
		if err := m.checkInput(ctx, job); err != nil {
			return store.Job{}, err
		}
	}
	if err := m.store.RetryJob(ctx, id); err != nil {
		return store.Job{}, err
	}
	m.wakeWorker()
	return m.store.Job(ctx, id)
}

// checkInput returns ErrUploadMissing if a file job has neither its upload nor
// a transcript.
func (m *Manager) checkInput(ctx context.Context, job store.Job) error {
	_, err := os.Stat(job.UploadPath)
	if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	t, err := m.store.LoadTranscript(ctx, job.VideoID)
	if err != nil {
		return err
	}
	if t == nil {
		return ErrUploadMissing
	}
	return nil
}

// Run processes jobs one at a time until ctx ends. It returns after the current
// job has stopped and its status is saved. Call it once, and only when no other
// server uses the database: jobs marked as running are taken for leftovers.
func (m *Manager) Run(ctx context.Context) {
	for {
		err := m.interruptLeftovers(ctx)
		if err == nil {
			break
		}
		m.log.Error("cannot mark interrupted jobs", "error", err)
		if !sleep(ctx, retryDelay) {
			return
		}
	}
	m.cleanUploads(ctx)

	for ctx.Err() == nil {
		job, jobCtx, err := m.claim(ctx)
		switch {
		case err == nil:
			noteID, err := m.process(jobCtx, job)
			m.finish(ctx, jobCtx, job, noteID, err)
		case errors.Is(err, store.ErrNotFound):
			select {
			case <-ctx.Done():
			case <-m.wake:
			case <-time.After(pollInterval):
			}
		default:
			m.log.Error("cannot read the job queue", "error", err)
			sleep(ctx, retryDelay)
		}
	}
}

func (m *Manager) interruptLeftovers(ctx context.Context) error {
	ctx, cancel := writeContext(ctx)
	defer cancel()
	return m.store.InterruptRunningJobs(ctx)
}

// claim takes the next job and returns the context to process it with.
func (m *Manager) claim(ctx context.Context) (store.Job, context.Context, error) {
	claimCtx, cancel := writeContext(ctx)
	defer cancel()
	m.mu.Lock()
	defer m.mu.Unlock()

	job, err := m.store.ClaimNextJob(claimCtx)
	if err != nil {
		return store.Job{}, nil, err
	}
	jobCtx, cancelJob := context.WithCancelCause(ctx)
	m.runningID, m.cancelRunning = job.ID, cancelJob
	return job, jobCtx, nil
}

// panicError is returned for a processor that panicked.
type panicError struct{}

func (e panicError) Error() string {
	return "the job stopped because of a bug: see the server log"
}

func (m *Manager) process(ctx context.Context, job store.Job) (noteID int64, err error) {
	defer func() {
		if v := recover(); v != nil {
			m.log.Error("job panicked", "job", job.ID, "panic", v, "stack", string(debug.Stack()))
			err = panicError{}
		}
	}()
	m.log.Info("job started", "job", job.ID, "video", job.VideoID)
	return m.processor.Process(ctx, job, m.reporter(ctx, job.ID))
}

// reporter saves progress when it changes. Losing progress is not worth
// stopping a job for, so errors are only logged.
func (m *Manager) reporter(ctx context.Context, id int64) Report {
	const unknown = -1
	var (
		mu          sync.Mutex
		lastStage   store.Stage
		lastPercent = unknown
	)
	return func(stage store.Stage, percent *int) {
		mu.Lock()
		defer mu.Unlock()
		value := unknown
		if percent != nil {
			value = *percent
		}
		if ctx.Err() != nil || (stage == lastStage && value == lastPercent) {
			return
		}
		lastStage, lastPercent = stage, value
		if err := m.store.SetJobProgress(ctx, id, stage, percent); err != nil {
			m.log.Warn("cannot save job progress", "job", id, "error", err)
		}
	}
}

// finish saves the result of a job. It keeps trying until the server stops,
// because the job would otherwise stay running until the next start.
func (m *Manager) finish(ctx, jobCtx context.Context, job store.Job, noteID int64, jobErr error) {
	m.mu.Lock()
	// From here on the result is fixed and the job can no longer be cancelled.
	status := outcome(jobCtx, jobErr)
	m.cancelRunning(nil)
	m.runningID, m.cancelRunning = 0, nil
	err := m.saveResult(ctx, job, status, noteID, jobErr)
	m.mu.Unlock()

	for stopped := 0; err != nil; {
		m.log.Error("cannot save the job's result", "job", job.ID, "status", status, "error", err)
		if errors.Is(err, store.ErrState) || errors.Is(err, store.ErrNotFound) {
			return
		}
		if !sleep(ctx, retryDelay) {
			if stopped++; stopped == stopAttempts {
				return
			}
			time.Sleep(stopDelay)
		}
		m.mu.Lock()
		err = m.saveResult(ctx, job, status, noteID, jobErr)
		m.mu.Unlock()
	}
	if status == store.Failed {
		m.log.Warn("job failed", "job", job.ID, "error", jobErr)
	} else {
		m.log.Info("job ended", "job", job.ID, "status", status)
	}
}

func outcome(jobCtx context.Context, err error) store.JobStatus {
	if err == nil {
		return store.Done
	}
	if _, ok := errors.AsType[panicError](err); ok {
		return store.Failed
	}
	switch {
	case errors.Is(context.Cause(jobCtx), errCancelled):
		return store.Cancelled
	case jobCtx.Err() != nil:
		return store.Interrupted
	default:
		return store.Failed
	}
}

// saveResult writes the final status and deletes an upload that is no longer
// needed. The caller holds m.mu.
func (m *Manager) saveResult(ctx context.Context, job store.Job, status store.JobStatus, noteID int64, jobErr error) error {
	ctx, cancel := writeContext(ctx)
	defer cancel()
	var note *int64
	message := ""
	switch status {
	case store.Done:
		note = &noteID
	case store.Failed:
		message = jobErr.Error()
	}
	if err := m.store.FinishJob(ctx, job.ID, status, note, message); err != nil {
		return fmt.Errorf("finish job: %w", err)
	}
	if status == store.Done || status == store.Cancelled {
		m.removeUpload(job)
	}
	return nil
}

func (m *Manager) wakeWorker() {
	select {
	case m.wake <- struct{}{}:
	default: // a wake-up is already waiting
	}
}

// writeContext is for database writes that must not be left half known because
// a client disconnected or the server is stopping.
func writeContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
}

// sleep reports false if ctx ended first.
func sleep(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}
