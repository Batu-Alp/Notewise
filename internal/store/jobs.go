package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	sqlite3 "modernc.org/sqlite/lib"
)

// nextQueuePos is the end of the queue. Jobs are never deleted, so it only grows.
const nextQueuePos = "(SELECT coalesce(max(queue_pos), 0) + 1 FROM jobs)"

const selectJobs = `
	SELECT j.id, j.video_id, j.source, j.input, j.upload_path, j.language, j.detail, coalesce(v.title, ''),
		j.status, j.stage, j.percent, j.error, j.note_id, j.created_at, j.started_at, j.finished_at
	FROM jobs j LEFT JOIN videos v ON v.id = j.video_id `

func scanJob(row scanner) (Job, error) {
	var j Job
	var created int64
	var started, finished *int64
	err := row.Scan(&j.ID, &j.VideoID, &j.Source, &j.Input, &j.UploadPath, &j.Language, &j.Detail, &j.Title,
		&j.Status, &j.Stage, &j.Percent, &j.Error, &j.NoteID, &created, &started, &finished)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	if err != nil {
		return Job{}, err
	}
	j.CreatedAt = fromMillis(created)
	if started != nil {
		j.StartedAt = new(fromMillis(*started))
	}
	if finished != nil {
		j.FinishedAt = new(fromMillis(*finished))
	}
	return j, nil
}

// CreateJob adds a job to the end of the queue or returns ErrDuplicate.
func (s *Store) CreateJob(ctx context.Context, j NewJob) (Job, error) {
	var job Job
	err := s.write(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `
			INSERT INTO jobs (video_id, source, input, upload_path, language, detail, created_at, queue_pos)
			VALUES (?, ?, ?, ?, ?, ?, ?, `+nextQueuePos+`)`,
			j.VideoID, j.Source, j.Input, j.UploadPath, j.Language, j.Detail, time.Now().UnixMilli())
		if err != nil {
			return duplicate(err)
		}
		id, err := result.LastInsertId()
		if err != nil {
			return err
		}
		job, err = scanJob(tx.QueryRowContext(ctx, selectJobs+"WHERE j.id = ?", id))
		return err
	})
	if err != nil {
		return Job{}, fmt.Errorf("create job: %w", err)
	}
	return job, nil
}

// duplicate translates a violation of jobs_active, the only unique index of
// the table.
func duplicate(err error) error {
	if errorCode(err) == sqlite3.SQLITE_CONSTRAINT_UNIQUE {
		return ErrDuplicate
	}
	return err
}

// Jobs returns the newest jobs first, at most limit.
func (s *Store) Jobs(ctx context.Context, limit int) ([]Job, error) {
	rows, err := s.db.QueryContext(ctx, selectJobs+"ORDER BY j.id DESC LIMIT ?", limit)
	if err != nil {
		return nil, fmt.Errorf("list jobs: %w", err)
	}
	defer rows.Close()
	var jobs []Job
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, fmt.Errorf("list jobs: %w", err)
		}
		jobs = append(jobs, j)
	}
	return jobs, rows.Err()
}

// Job returns one job or ErrNotFound.
func (s *Store) Job(ctx context.Context, id int64) (Job, error) {
	j, err := scanJob(s.db.QueryRowContext(ctx, selectJobs+"WHERE j.id = ?", id))
	if err != nil {
		return Job{}, fmt.Errorf("job %d: %w", id, err)
	}
	return j, nil
}

// ClaimNextJob marks the job that was queued first as running and returns it.
// It returns ErrNotFound when the queue is empty.
func (s *Store) ClaimNextJob(ctx context.Context) (Job, error) {
	var job Job
	err := s.write(ctx, func(tx *sql.Tx) error {
		var id int64
		err := tx.QueryRowContext(ctx, `
			UPDATE jobs SET status = 'running', started_at = ?
			WHERE id = (SELECT id FROM jobs WHERE status = 'queued' ORDER BY queue_pos LIMIT 1)
			RETURNING id`, time.Now().UnixMilli()).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		job, err = scanJob(tx.QueryRowContext(ctx, selectJobs+"WHERE j.id = ?", id))
		return err
	})
	if err != nil {
		return Job{}, fmt.Errorf("claim job: %w", err)
	}
	return job, nil
}

// SetJobProgress saves what a running job is doing, or returns ErrState.
func (s *Store) SetJobProgress(ctx context.Context, id int64, stage Stage, percent *int) error {
	return s.changeJob(ctx, id, "status = 'running'", "stage = ?, percent = ?", stage, percent)
}

// FinishJob ends a running job, or returns ErrState. noteID is for done jobs
// and message for failed ones; they are ignored for other statuses.
func (s *Store) FinishJob(ctx context.Context, id int64, status JobStatus, noteID *int64, message string) error {
	switch status {
	case Done, Failed, Cancelled, Interrupted:
	default:
		return fmt.Errorf("job %d cannot finish as %q", id, status)
	}
	if status != Done {
		noteID = nil
	}
	if status != Failed {
		message = ""
	}
	// The user may have deleted the note already. The subquery is NULL then.
	return s.changeJob(ctx, id, "status = 'running'", `
		status = ?, note_id = (SELECT id FROM notes WHERE id = ?), error = ?, finished_at = ?,
		stage = '', percent = NULL`,
		status, noteID, message, time.Now().UnixMilli())
}

// CancelQueuedJob cancels a job that has not started, or returns ErrState.
func (s *Store) CancelQueuedJob(ctx context.Context, id int64) error {
	return s.changeJob(ctx, id, "status = 'queued'", "status = 'cancelled', finished_at = ?", time.Now().UnixMilli())
}

// RetryJob puts a failed, cancelled or interrupted job at the end of the queue
// and clears its old result. Other statuses return ErrState. It returns
// ErrDuplicate when the same job is already queued or running.
func (s *Store) RetryJob(ctx context.Context, id int64) error {
	return s.changeJob(ctx, id, "status IN ('failed', 'cancelled', 'interrupted')", `
		status = 'queued', queue_pos = `+nextQueuePos+`, error = '', note_id = NULL,
		started_at = NULL, finished_at = NULL, stage = '', percent = NULL`)
}

// changeJob updates a job if the condition allowed holds.
func (s *Store) changeJob(ctx context.Context, id int64, allowed, set string, args ...any) error {
	err := s.write(ctx, func(tx *sql.Tx) error {
		var ok bool
		err := tx.QueryRowContext(ctx, "SELECT "+allowed+" FROM jobs WHERE id = ?", id).Scan(&ok)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return ErrNotFound
		case err != nil:
			return err
		case !ok:
			return ErrState
		}
		_, err = tx.ExecContext(ctx, "UPDATE jobs SET "+set+" WHERE id = ?", append(args, id)...)
		return duplicate(err)
	})
	if err != nil {
		return fmt.Errorf("job %d: %w", id, err)
	}
	return nil
}

// InterruptRunningJobs marks jobs left running by a stopped server.
func (s *Store) InterruptRunningJobs(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE jobs SET status = 'interrupted', finished_at = ?, stage = '', percent = NULL
		WHERE status = 'running'`, time.Now().UnixMilli())
	if err != nil {
		return fmt.Errorf("interrupt running jobs: %w", err)
	}
	return nil
}
