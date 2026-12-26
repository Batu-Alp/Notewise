package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Batu-Alp/Notewise/internal/jobs/jobstest"
	"github.com/Batu-Alp/Notewise/internal/store"
	"github.com/Batu-Alp/Notewise/internal/transcript"
)

type processorFunc func(ctx context.Context, job store.Job, report Report) (int64, error)

func (f processorFunc) Process(ctx context.Context, job store.Job, report Report) (int64, error) {
	return f(ctx, job, report)
}

// untilCancelled works for ever, like a long transcription.
func untilCancelled(ctx context.Context, _ store.Job, _ Report) (int64, error) {
	<-ctx.Done()
	return 0, fmt.Errorf("whisper: %w", ctx.Err())
}

func youtubeJob(id string) store.NewJob {
	return store.NewJob{VideoID: id, Source: store.YouTube, Language: "tr", Detail: "normal"}
}

func fileJob(t *testing.T, dir, name string) store.NewJob {
	t.Helper()
	path := filepath.Join(dir, UploadPrefix+name)
	if err := os.WriteFile(path, []byte(name), 0o600); err != nil {
		t.Fatal(err)
	}
	return store.NewJob{VideoID: "file-" + name, Source: store.File, UploadPath: path, Language: "tr", Detail: "normal"}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func newManager(s Store, p processorFunc, dir string) *Manager {
	return New(s, p, dir, slog.New(slog.DiscardHandler))
}

// start runs the manager in a synctest bubble. The returned function stops it
// and waits for Run to return.
func start(t *testing.T, m *Manager) (stop func()) {
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		m.Run(ctx)
	}()
	stop = func() {
		cancel()
		<-done
	}
	t.Cleanup(stop)
	return stop
}

func create(t *testing.T, m *Manager, j store.NewJob) int64 {
	t.Helper()
	job, err := m.Create(t.Context(), j)
	if err != nil {
		t.Fatal(err)
	}
	return job.ID
}

func wantStatus(t *testing.T, s *jobstest.Store, id int64, want store.JobStatus) store.Job {
	t.Helper()
	job, err := s.Job(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != want {
		t.Fatalf("job %d is %s (error %q), want %s", id, job.Status, job.Error, want)
	}
	return job
}

func TestJobsRunInOrderOneAtATime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &jobstest.Store{}
		var active atomic.Int32
		var order []string
		m := newManager(s, func(_ context.Context, job store.Job, _ Report) (int64, error) {
			if active.Add(1) != 1 {
				t.Error("two jobs run at the same time")
			}
			defer active.Add(-1)
			order = append(order, job.VideoID)
			time.Sleep(time.Minute)
			return job.ID * 10, nil
		}, "")
		create(t, m, youtubeJob("a"))
		create(t, m, youtubeJob("b"))
		start(t, m)
		synctest.Wait()
		create(t, m, youtubeJob("c"))

		if _, err := m.Create(t.Context(), youtubeJob("a")); !errors.Is(err, store.ErrDuplicate) {
			t.Errorf("duplicate: got error %v", err)
		}
		time.Sleep(4 * time.Minute)
		synctest.Wait()
		if want := []string{"a", "b", "c"}; !slices.Equal(order, want) {
			t.Errorf("order = %v, want %v", order, want)
		}
		for id := range int64(3) {
			job := wantStatus(t, s, id+1, store.Done)
			if job.NoteID == nil || *job.NoteID != job.ID*10 {
				t.Errorf("job %d: note ID = %v", job.ID, job.NoteID)
			}
		}
	})
}

func TestCreateWakesIdleWorker(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &jobstest.Store{}
		m := newManager(s, func(context.Context, store.Job, Report) (int64, error) { return 1, nil }, "")
		start(t, m)
		synctest.Wait()
		begin := time.Now()
		id := create(t, m, youtubeJob("a"))
		synctest.Wait()
		wantStatus(t, s, id, store.Done)
		if waited := time.Since(begin); waited != 0 {
			t.Errorf("the job waited %v", waited)
		}
	})
}

func TestFailedJobKeepsUploadAndCanBeRetried(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &jobstest.Store{}
		dir := t.TempDir()
		fail := true
		m := newManager(s, func(context.Context, store.Job, Report) (int64, error) {
			if fail {
				return 0, errors.New("no speech found")
			}
			return 5, nil
		}, dir)
		start(t, m)
		newJob := fileJob(t, dir, "a")
		id := create(t, m, newJob)
		synctest.Wait()
		if job := wantStatus(t, s, id, store.Failed); job.Error != "no speech found" {
			t.Errorf("error = %q", job.Error)
		}
		if !exists(newJob.UploadPath) {
			t.Fatal("the upload of a failed job was deleted")
		}

		fail = false
		job, err := m.Retry(t.Context(), id)
		if err != nil || job.Status != store.Queued {
			t.Fatalf("Retry = %s, %v", job.Status, err)
		}
		synctest.Wait()
		wantStatus(t, s, id, store.Done)
		if exists(newJob.UploadPath) {
			t.Error("the upload of a done job was kept")
		}
		if _, err := m.Retry(t.Context(), id); !errors.Is(err, store.ErrState) {
			t.Errorf("retry of a done job: got error %v", err)
		}
	})
}

func TestCancelQueuedJob(t *testing.T) {
	s := &jobstest.Store{}
	dir := t.TempDir()
	m := newManager(s, untilCancelled, dir)
	newJob := fileJob(t, dir, "a")
	id := create(t, m, newJob)
	job, err := m.Cancel(t.Context(), id)
	if err != nil || job.Status != store.Cancelled {
		t.Fatalf("Cancel = %s, %v", job.Status, err)
	}
	if exists(newJob.UploadPath) {
		t.Error("the upload was kept")
	}
	if _, err := m.Cancel(t.Context(), id); !errors.Is(err, store.ErrState) {
		t.Errorf("second cancel: got error %v", err)
	}
	if _, err := m.Cancel(t.Context(), 99); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("unknown job: got error %v", err)
	}
}

func TestCancelRunningJob(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &jobstest.Store{}
		dir := t.TempDir()
		m := newManager(s, untilCancelled, dir)
		start(t, m)
		newJob := fileJob(t, dir, "a")
		id := create(t, m, newJob)
		next := create(t, m, youtubeJob("b"))
		synctest.Wait()
		if job, err := m.Cancel(t.Context(), id); err != nil || job.Status != store.Running {
			t.Fatalf("Cancel = %s, %v", job.Status, err)
		}
		synctest.Wait()
		wantStatus(t, s, id, store.Cancelled)
		wantStatus(t, s, next, store.Running)
		if exists(newJob.UploadPath) {
			t.Error("the upload was kept")
		}
	})
}

func TestCancelAsProcessorSucceedsKeepsNote(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &jobstest.Store{}
		m := newManager(s, func(ctx context.Context, _ store.Job, _ Report) (int64, error) {
			<-ctx.Done()
			return 5, nil
		}, "")
		start(t, m)
		id := create(t, m, youtubeJob("a"))
		synctest.Wait()
		if _, err := m.Cancel(t.Context(), id); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		wantStatus(t, s, id, store.Done)
		if _, err := m.Cancel(t.Context(), id); !errors.Is(err, store.ErrState) {
			t.Errorf("cancel of a done job: got error %v", err)
		}
	})
}

// Cancel must always end in a cancelled job, whether it hits the job before,
// during or after the claim.
func TestCancelRacesWithClaim(t *testing.T) {
	for range 200 {
		s := &jobstest.Store{}
		m := newManager(s, untilCancelled, "")
		ctx, stop := context.WithCancel(t.Context())
		done := make(chan struct{})
		id := create(t, m, youtubeJob("a"))
		go func() {
			defer close(done)
			m.Run(ctx)
		}()
		if _, err := m.Cancel(ctx, id); err != nil {
			t.Fatal(err)
		}
		// The next job runs only when the first has ended.
		next := create(t, m, youtubeJob("b"))
		for {
			if job, err := s.Job(ctx, next); err != nil {
				t.Fatal(err)
			} else if job.Status == store.Running {
				break
			}
			time.Sleep(100 * time.Microsecond)
		}
		wantStatus(t, s, id, store.Cancelled)
		stop()
		<-done
	}
}

func TestShutdownInterruptsJob(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &jobstest.Store{}
		dir := t.TempDir()
		m := newManager(s, func(ctx context.Context, job store.Job, report Report) (int64, error) {
			_, err := untilCancelled(ctx, job, report)
			time.Sleep(3 * time.Second) // external programs need time to stop
			return 0, err
		}, dir)
		stop := start(t, m)
		newJob := fileJob(t, dir, "a")
		id := create(t, m, newJob)
		waiting := create(t, m, youtubeJob("b"))
		synctest.Wait()
		stop()
		wantStatus(t, s, id, store.Interrupted)
		wantStatus(t, s, waiting, store.Queued)
		if !exists(newJob.UploadPath) {
			t.Error("the upload of an interrupted job was deleted")
		}
	})
}

func TestStartInterruptsLeftoverJobs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		failures := 2
		s := &jobstest.Store{}
		s.Fail = func(method string) error {
			if method == "InterruptRunningJobs" && failures > 0 {
				failures--
				return errors.New("database is locked")
			}
			return nil
		}
		m := newManager(s, func(_ context.Context, job store.Job, _ Report) (int64, error) {
			if job.VideoID == "old" {
				t.Error("a leftover job was started again")
			}
			return 1, nil
		}, "")
		old := s.AddJob(store.Job{NewJob: youtubeJob("old"), Status: store.Running})
		id := create(t, m, youtubeJob("new"))
		start(t, m)
		synctest.Wait()
		wantStatus(t, s, id, store.Queued) // not before the leftovers are marked
		time.Sleep(time.Minute)
		wantStatus(t, s, old, store.Interrupted)
		wantStatus(t, s, id, store.Done)
	})
}

func TestPanicFailsOnlyTheJob(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &jobstest.Store{}
		m := newManager(s, func(_ context.Context, job store.Job, _ Report) (int64, error) {
			if job.VideoID == "bad" {
				panic("secret detail")
			}
			return 1, nil
		}, "")
		var log strings.Builder
		m.log = slog.New(slog.NewTextHandler(&log, nil))
		stop := start(t, m)
		bad := create(t, m, youtubeJob("bad"))
		good := create(t, m, youtubeJob("good"))
		synctest.Wait()
		job := wantStatus(t, s, bad, store.Failed)
		if job.Error == "" || strings.Contains(job.Error, "secret") {
			t.Errorf("error = %q", job.Error)
		}
		wantStatus(t, s, good, store.Done)
		stop()
		if !strings.Contains(log.String(), "secret detail") || !strings.Contains(log.String(), "manager_test.go") {
			t.Errorf("the log has no panic value or stack:\n%s", log.String())
		}
	})
}

func TestResultIsSavedAfterStoreErrors(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		failures := 20
		s := &jobstest.Store{}
		s.Fail = func(method string) error {
			if method == "FinishJob" && failures > 0 {
				failures--
				return errors.New("database is locked")
			}
			return nil
		}
		dir := t.TempDir()
		m := newManager(s, func(context.Context, store.Job, Report) (int64, error) { return 1, nil }, dir)
		start(t, m)
		newJob := fileJob(t, dir, "a")
		id := create(t, m, newJob)
		synctest.Wait()
		wantStatus(t, s, id, store.Running)
		if !exists(newJob.UploadPath) {
			t.Error("the upload was deleted before the status was saved")
		}
		if _, err := m.Cancel(t.Context(), id); !errors.Is(err, store.ErrState) {
			t.Errorf("cancel of a finished job: got error %v", err)
		}
		time.Sleep(5 * time.Minute)
		wantStatus(t, s, id, store.Done)
		if exists(newJob.UploadPath) {
			t.Error("the upload was kept")
		}
	})
}

func TestShutdownWithBrokenStore(t *testing.T) {
	for name, failures := range map[string]int{"recovers": 3, "stays broken": 1000} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := &jobstest.Store{}
				s.Fail = func(method string) error {
					if method == "FinishJob" && failures > 0 {
						failures--
						return errors.New("database is locked")
					}
					return nil
				}
				m := newManager(s, untilCancelled, "")
				stop := start(t, m)
				id := create(t, m, youtubeJob("a"))
				synctest.Wait()
				begin := time.Now()
				stop()
				if took := time.Since(begin); took > 2*time.Second {
					t.Errorf("stopping took %v", took)
				}
				want := store.Interrupted
				if name == "stays broken" {
					want = store.Running // marked at the next start
				}
				wantStatus(t, s, id, want)
			})
		})
	}
}

func TestStoreErrorsDoNotCauseHotLoop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		claims := 0
		s := &jobstest.Store{}
		s.Fail = func(method string) error {
			if method == "ClaimNextJob" {
				claims++
				return errors.New("disk error")
			}
			return nil
		}
		m := newManager(s, untilCancelled, "")
		stop := start(t, m)
		time.Sleep(time.Minute)
		stop()
		if claims < 2 || claims > 15 {
			t.Errorf("%d claims in a minute", claims)
		}
	})
}

func TestProgressIsSavedOnlyWhenItChanges(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		writes := 0
		s := &jobstest.Store{}
		s.Fail = func(method string) error {
			if method != "SetJobProgress" {
				return nil
			}
			if writes++; writes == 4 {
				return errors.New("disk error")
			}
			return nil
		}
		m := newManager(s, func(_ context.Context, _ store.Job, report Report) (int64, error) {
			percent := 0
			report(store.StageAudio, nil)
			report(store.StageAudio, nil)
			report(store.StageTranscribing, &percent)
			report(store.StageTranscribing, &percent)
			percent = 1 // the same pointer with a new value
			report(store.StageTranscribing, &percent)
			report(store.StageWriting, nil) // cannot be saved
			return 1, nil
		}, "")
		start(t, m)
		id := create(t, m, youtubeJob("a"))
		synctest.Wait()
		wantStatus(t, s, id, store.Done)
		want := []jobstest.Progress{{Stage: store.StageAudio, Percent: -1}, {Stage: store.StageTranscribing}, {Stage: store.StageTranscribing, Percent: 1}}
		if got := s.Progress(); !slices.Equal(got, want) {
			t.Errorf("progress = %v, want %v", got, want)
		}
	})
}

func TestRetryWithoutUpload(t *testing.T) {
	s := &jobstest.Store{}
	dir := t.TempDir()
	m := newManager(s, untilCancelled, dir)
	id := create(t, m, fileJob(t, dir, "a"))
	if _, err := m.Cancel(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Retry(t.Context(), id); !errors.Is(err, ErrUploadMissing) {
		t.Fatalf("got error %v, want ErrUploadMissing", err)
	}
	wantStatus(t, s, id, store.Cancelled)

	s.AddTranscript(&transcript.Transcript{VideoID: "file-a"})
	if _, err := m.Retry(t.Context(), id); err != nil {
		t.Fatalf("with a saved transcript: %v", err)
	}
	wantStatus(t, s, id, store.Queued)
}

func TestRetryDuplicate(t *testing.T) {
	s := &jobstest.Store{}
	m := newManager(s, untilCancelled, "")
	id := s.AddJob(store.Job{NewJob: youtubeJob("a"), Status: store.Failed})
	create(t, m, youtubeJob("a"))
	if _, err := m.Retry(t.Context(), id); !errors.Is(err, store.ErrDuplicate) {
		t.Errorf("got error %v", err)
	}
	if _, err := m.Retry(t.Context(), 99); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("unknown job: got error %v", err)
	}
}

func TestCleanUploads(t *testing.T) {
	s := &jobstest.Store{}
	dir := t.TempDir()
	m := newManager(s, untilCancelled, dir)
	const day = 24 * time.Hour
	ago := func(d time.Duration) *time.Time {
		at := time.Now().Add(-d)
		return &at
	}
	tests := []struct {
		name       string
		status     store.JobStatus // empty for no job
		fileAge    time.Duration
		finishedAt *time.Time
		keep       bool
	}{
		{"queued", store.Queued, 30 * day, nil, true},
		{"failed-lately", store.Failed, 30 * day, ago(6 * day), true},
		{"failed-long-ago", store.Failed, 30 * day, ago(8 * day), false},
		{"interrupted-lately", store.Interrupted, 30 * day, ago(6 * day), true},
		{"interrupted-long-ago", store.Interrupted, 30 * day, ago(8 * day), false},
		{"done", store.Done, 2 * day, ago(2 * day), false},
		{"cancelled", store.Cancelled, 2 * day, ago(2 * day), false},
		{"orphan-new", "", day / 2, nil, true},
		{"orphan-old", "", 2 * day, nil, false},
	}
	for _, tt := range tests {
		job := fileJob(t, dir, tt.name)
		if err := os.Chtimes(job.UploadPath, time.Time{}, *ago(tt.fileAge)); err != nil {
			t.Fatal(err)
		}
		if tt.status != "" {
			s.AddJob(store.Job{NewJob: job, Status: tt.status, FinishedAt: tt.finishedAt})
		}
	}
	for i := range 150 { // the jobs above are no longer among the newest 100
		s.AddJob(store.Job{NewJob: youtubeJob(fmt.Sprint(i)), Status: store.Done})
	}
	other := filepath.Join(dir, "other.mp4")
	if err := os.WriteFile(other, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(other, time.Time{}, *ago(30 * day)); err != nil {
		t.Fatal(err)
	}

	m.cleanUploads(t.Context())

	for _, tt := range tests {
		if got := exists(filepath.Join(dir, UploadPrefix+tt.name)); got != tt.keep {
			t.Errorf("%s: kept = %v, want %v", tt.name, got, tt.keep)
		}
	}
	if !exists(other) {
		t.Error("a file that is not an upload was deleted")
	}
}

func TestCleanUploadsKeepsFilesWhenJobsAreUnknown(t *testing.T) {
	s := &jobstest.Store{Fail: func(string) error { return errors.New("disk error") }}
	dir := t.TempDir()
	path := fileJob(t, dir, "a").UploadPath
	if err := os.Chtimes(path, time.Time{}, time.Now().Add(-1000*time.Hour)); err != nil {
		t.Fatal(err)
	}
	newManager(s, untilCancelled, dir).cleanUploads(t.Context())
	if !exists(path) {
		t.Error("the file was deleted")
	}
}
