package store

import (
	"context"
	"errors"
	"time"

	"github.com/Batu-Alp/Notewise/internal/llm"
)

var errTODO = errors.New("not implemented")

// Import copies the files that the first version of Notewise wrote into the
// database: dataDir/transcripts/*.json, dataDir/usage.jsonl and
// dataDir/notes/*.md. The files stay in place. It is called on every start, so
// it must not import anything twice, nor bring back a deleted note.
func (s *Store) Import(ctx context.Context, dataDir string) (skipped []error, err error) {
	return nil, errTODO
}

// CreateJob adds a job to the end of the queue or returns ErrDuplicate.
func (s *Store) CreateJob(ctx context.Context, j NewJob) (Job, error) { return Job{}, errTODO }

// Jobs returns the newest jobs first, at most limit.
func (s *Store) Jobs(ctx context.Context, limit int) ([]Job, error) { return nil, errTODO }

// Job returns one job or ErrNotFound.
func (s *Store) Job(ctx context.Context, id int64) (Job, error) { return Job{}, errTODO }

// ClaimNextJob marks the job that was queued first as running and returns it.
// It returns ErrNotFound when the queue is empty.
func (s *Store) ClaimNextJob(ctx context.Context) (Job, error) { return Job{}, errTODO }

// SetJobProgress saves what a running job is doing, or returns ErrState.
func (s *Store) SetJobProgress(ctx context.Context, id int64, stage Stage, percent *int) error {
	return errTODO
}

// FinishJob ends a running job, or returns ErrState. noteID is for done jobs
// and message for failed ones.
func (s *Store) FinishJob(ctx context.Context, id int64, status JobStatus, noteID *int64, message string) error {
	return errTODO
}

// CancelQueuedJob cancels a job that has not started, or returns ErrState.
func (s *Store) CancelQueuedJob(ctx context.Context, id int64) error { return errTODO }

// RetryJob puts a failed, cancelled or interrupted job at the end of the queue
// and clears its old result. Other statuses return ErrState. It returns
// ErrDuplicate when the same job is already queued or running.
func (s *Store) RetryJob(ctx context.Context, id int64) error { return errTODO }

// InterruptRunningJobs marks jobs left running by a stopped server.
func (s *Store) InterruptRunningJobs(ctx context.Context) error { return errTODO }

// Usage sums up the calendar month that now is in, in now's time zone.
func (s *Store) Usage(ctx context.Context, now time.Time) (UsageSummary, error) {
	return UsageSummary{}, errTODO
}

// The store is the ledger of the spending limit.
var _ llm.Ledger = (*Store)(nil)

// Reserve implements llm.Ledger.
func (s *Store) Reserve(ctx context.Context, e llm.Entry, limitUSD float64) (int64, error) {
	return 0, errTODO
}

// Settle implements llm.Ledger.
func (s *Store) Settle(ctx context.Context, id int64, e llm.Entry) error { return errTODO }

// Release implements llm.Ledger.
func (s *Store) Release(ctx context.Context, id int64) error { return errTODO }
