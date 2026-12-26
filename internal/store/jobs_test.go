package store

import (
	"context"
	"errors"
	"math"
	"sync/atomic"
	"testing"
)

func newJob(videoID string) NewJob {
	return NewJob{VideoID: videoID, Source: YouTube, Input: "https://youtu.be/" + videoID, Language: "tr", Detail: "normal"}
}

func createJob(t *testing.T, s *Store, videoID string) Job {
	t.Helper()
	j, err := s.CreateJob(t.Context(), newJob(videoID))
	must(t, err)
	return j
}

func getJob(t *testing.T, s *Store, id int64) Job {
	t.Helper()
	j, err := s.Job(t.Context(), id)
	must(t, err)
	return j
}

func createNote(t *testing.T, s *Store, videoID string) int64 {
	t.Helper()
	must(t, s.UpsertVideo(t.Context(), Video{ID: videoID, Source: YouTube, Title: "Başlık"}))
	id, err := s.CreateNote(t.Context(), testNote(videoID))
	must(t, err)
	return id
}

func TestJobLife(t *testing.T) {
	s := openTest(t)
	request := NewJob{VideoID: "file-0123456789abcdef", Source: File, Input: "ders 1.mp4", UploadPath: `C:\ü\1.mp4`, Language: "en", Detail: "short"}
	j, err := s.CreateJob(t.Context(), request)
	must(t, err)
	if j.NewJob != request || j.Status != Queued || j.Title != "" || j.CreatedAt.IsZero() || j.StartedAt != nil || j.FinishedAt != nil {
		t.Errorf("new job: %+v", j)
	}

	claimed, err := s.ClaimNextJob(t.Context())
	must(t, err)
	if claimed.ID != j.ID || claimed.Status != Running || claimed.StartedAt == nil || claimed.CreatedAt != j.CreatedAt {
		t.Errorf("claimed job: %+v", claimed)
	}
	must(t, s.SetJobProgress(t.Context(), j.ID, StageTranscribing, new(40)))
	if j := getJob(t, s, j.ID); j.Stage != StageTranscribing || j.Percent == nil || *j.Percent != 40 {
		t.Errorf("job in progress: %+v", j)
	}
	if err := s.SetJobProgress(t.Context(), j.ID, StageTranscribing, new(101)); err == nil {
		t.Error("accepted 101 percent")
	}
	must(t, s.SetJobProgress(t.Context(), j.ID, StageWriting, nil))
	if j := getJob(t, s, j.ID); j.Stage != StageWriting || j.Percent != nil {
		t.Errorf("job in progress: %+v", j)
	}

	noteID := createNote(t, s, request.VideoID)
	must(t, s.FinishJob(t.Context(), j.ID, Done, &noteID, "ignored"))
	j = getJob(t, s, j.ID)
	if j.Status != Done || j.Stage != "" || j.NoteID == nil || *j.NoteID != noteID || j.Error != "" || j.FinishedAt == nil || j.Title != "Başlık" {
		t.Errorf("finished job: %+v", j)
	}
	must(t, s.DeleteNote(t.Context(), noteID))
	if j := getJob(t, s, j.ID); j.Status != Done || j.NoteID != nil {
		t.Errorf("job after its note was deleted: %+v", j)
	}
}

func TestFinishJobAfterNoteWasDeleted(t *testing.T) {
	s := openTest(t)
	j := createJob(t, s, "a")
	_, err := s.ClaimNextJob(t.Context())
	must(t, err)
	noteID := createNote(t, s, "a")
	must(t, s.DeleteNote(t.Context(), noteID))
	must(t, s.FinishJob(t.Context(), j.ID, Done, &noteID, ""))
	if j := getJob(t, s, j.ID); j.Status != Done || j.NoteID != nil {
		t.Errorf("got %+v", j)
	}
}

// jobWith returns the ID of a new job with this status.
func jobWith(t *testing.T, s *Store, status JobStatus) int64 {
	t.Helper()
	j := createJob(t, s, "video")
	if status == Queued {
		return j.ID
	}
	_, err := s.ClaimNextJob(t.Context())
	must(t, err)
	must(t, s.SetJobProgress(t.Context(), j.ID, StageTranscribing, new(5)))
	if status != Running {
		must(t, s.FinishJob(t.Context(), j.ID, status, nil, "reason"))
	}
	return j.ID
}

func TestJobTransitions(t *testing.T) {
	all := []JobStatus{Queued, Running, Done, Failed, Cancelled, Interrupted}
	finish := func(status JobStatus) func(*Store, context.Context, int64) error {
		return func(s *Store, ctx context.Context, id int64) error {
			return s.FinishJob(ctx, id, status, nil, "reason")
		}
	}
	for name, change := range map[string]struct {
		do   func(*Store, context.Context, int64) error
		from map[JobStatus]bool
		to   JobStatus
	}{
		"progress": {func(s *Store, ctx context.Context, id int64) error { return s.SetJobProgress(ctx, id, StageAudio, nil) },
			map[JobStatus]bool{Running: true}, Running},
		"done":        {finish(Done), map[JobStatus]bool{Running: true}, Done},
		"failed":      {finish(Failed), map[JobStatus]bool{Running: true}, Failed},
		"cancelled":   {finish(Cancelled), map[JobStatus]bool{Running: true}, Cancelled},
		"interrupted": {finish(Interrupted), map[JobStatus]bool{Running: true}, Interrupted},
		"cancel":      {(*Store).CancelQueuedJob, map[JobStatus]bool{Queued: true}, Cancelled},
		"retry":       {(*Store).RetryJob, map[JobStatus]bool{Failed: true, Cancelled: true, Interrupted: true}, Queued},
	} {
		t.Run(name, func(t *testing.T) {
			wantErr(t, change.do(openTest(t), t.Context(), 7), ErrNotFound)
			for _, status := range all {
				s := openTest(t)
				id := jobWith(t, s, status)
				before := getJob(t, s, id)
				err := change.do(s, t.Context(), id)
				after := getJob(t, s, id)
				if !change.from[status] {
					wantErr(t, err, ErrState)
					if after.Status != before.Status || after.Stage != before.Stage || after.Error != before.Error {
						t.Errorf("a refused change from %s left %+v", status, after)
					}
					continue
				}
				must(t, err)
				if after.Status != change.to {
					t.Errorf("from %s: got %s, want %s", status, after.Status, change.to)
				}
				if finished := after.Status != Queued && after.Status != Running; finished != (after.FinishedAt != nil) {
					t.Errorf("from %s: finished at %v", status, after.FinishedAt)
				}
				if after.Status != Running && (after.Stage != "" || after.Percent != nil) {
					t.Errorf("from %s: progress is left: %+v", status, after)
				}
				if (after.Error != "") != (after.Status == Failed) {
					t.Errorf("from %s: error is %q", status, after.Error)
				}
				if after.Status == Queued && after.StartedAt != nil {
					t.Errorf("from %s: still has a start time", status)
				}
			}
		})
	}

	s := openTest(t)
	id := jobWith(t, s, Running)
	if err := s.FinishJob(t.Context(), id, Queued, nil, ""); err == nil {
		t.Error("finished a job as queued")
	}
}

func TestInterruptRunningJobs(t *testing.T) {
	s := openTest(t)
	running := jobWith(t, s, Running)
	queued := createJob(t, s, "other").ID
	must(t, s.InterruptRunningJobs(t.Context()))
	if j := getJob(t, s, running); j.Status != Interrupted || j.Stage != "" || j.Percent != nil || j.FinishedAt == nil {
		t.Errorf("running job: %+v", j)
	}
	if j := getJob(t, s, queued); j.Status != Queued {
		t.Errorf("queued job: %+v", j)
	}
}

func TestQueueOrder(t *testing.T) {
	s := openTest(t)
	_, err := s.ClaimNextJob(t.Context())
	wantErr(t, err, ErrNotFound)
	a, b, c := createJob(t, s, "a"), createJob(t, s, "b"), createJob(t, s, "c")
	must(t, s.CancelQueuedJob(t.Context(), a.ID))
	must(t, s.RetryJob(t.Context(), a.ID))
	d := createJob(t, s, "d")
	for _, want := range []int64{b.ID, c.ID, a.ID, d.ID} {
		if j, err := s.ClaimNextJob(t.Context()); err != nil || j.ID != want {
			t.Fatalf("claimed %d, %v, want %d", j.ID, err, want)
		}
	}
	jobs, err := s.Jobs(t.Context(), 3)
	must(t, err)
	if len(jobs) != 3 || jobs[0].ID != d.ID || jobs[1].ID != c.ID || jobs[2].ID != b.ID {
		t.Errorf("wrong list: %+v", jobs)
	}
}

// The cleanup of uploads needs every job, or it would delete files in use.
func TestJobsDoesNotClampTheLimit(t *testing.T) {
	s := openTest(t)
	const n = 1500
	_, err := s.db.Exec(`
		WITH RECURSIVE i (n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM i WHERE n < ?)
		INSERT INTO jobs (video_id, source, input, upload_path, language, detail, queue_pos, created_at)
		SELECT 'v' || n, 'file', '', '', 'tr', 'short', n, 0 FROM i`, n)
	must(t, err)
	if jobs, err := s.Jobs(t.Context(), math.MaxInt32); err != nil || len(jobs) != n {
		t.Errorf("got %d jobs, %v, want %d", len(jobs), err, n)
	}
}

func TestDuplicateJobs(t *testing.T) {
	s := openTest(t)
	first := createJob(t, s, "a")
	_, err := s.CreateJob(t.Context(), newJob("a"))
	wantErr(t, err, ErrDuplicate)
	other := newJob("a")
	other.Language = "en"
	_, err = s.CreateJob(t.Context(), other)
	must(t, err)

	_, err = s.ClaimNextJob(t.Context())
	must(t, err)
	_, err = s.CreateJob(t.Context(), newJob("a"))
	wantErr(t, err, ErrDuplicate) // also while it runs
	must(t, s.FinishJob(t.Context(), first.ID, Failed, nil, "x"))
	createJob(t, s, "a")
	wantErr(t, s.RetryJob(t.Context(), first.ID), ErrDuplicate)
	if j := getJob(t, s, first.ID); j.Status != Failed || j.Error != "x" {
		t.Errorf("a refused retry changed the job: %+v", j)
	}
}

func TestJobsConcurrently(t *testing.T) {
	path := testPath(t)
	stores := []*Store{openAt(t, path), openAt(t, path)}

	const jobs = 10
	var created atomic.Int32
	parallel(4*jobs, func(i int) { // every job four times
		_, err := stores[i%2].CreateJob(context.Background(), newJob(string(rune('a'+i/4))))
		if err == nil {
			created.Add(1)
		} else if !errors.Is(err, ErrDuplicate) {
			t.Error(err)
		}
	})
	if created.Load() != jobs {
		t.Errorf("created %d jobs, want %d", created.Load(), jobs)
	}

	var claims [jobs + 1]atomic.Int32
	var empty atomic.Int32
	parallel(2*jobs, func(i int) {
		j, err := stores[i%2].ClaimNextJob(context.Background())
		if errors.Is(err, ErrNotFound) {
			empty.Add(1)
		} else if err != nil {
			t.Error(err)
		} else {
			claims[j.ID].Add(1)
		}
	})
	for id := 1; id <= jobs; id++ {
		if n := claims[id].Load(); n != 1 {
			t.Errorf("job %d was claimed %d times", id, n)
		}
	}
	if empty.Load() != jobs {
		t.Errorf("the queue was empty %d times, want %d", empty.Load(), jobs)
	}
}

func TestCheckConstraints(t *testing.T) {
	s := openTest(t)
	job := newJob("a")
	job.Detail = "huge"
	if _, err := s.CreateJob(t.Context(), job); err == nil {
		t.Error("accepted an unknown detail level")
	}
	if err := s.UpsertVideo(t.Context(), Video{ID: "a", Source: "disk"}); err == nil {
		t.Error("accepted an unknown source")
	}
}
