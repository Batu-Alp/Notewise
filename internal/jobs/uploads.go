package jobs

import (
	"context"
	"errors"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Batu-Alp/Notewise/internal/store"
)

// UploadPrefix starts the name of every uploaded file. Other files in the
// upload directory are never deleted. The rest of the name must be unique for
// ever, because a job may still name a file that is gone.
const UploadPrefix = "upload-"

const (
	orphanAge   = 24 * time.Hour     // uploads that no job can use
	retryPeriod = 7 * 24 * time.Hour // uploads kept for a retry
)

func (m *Manager) removeUpload(job store.Job) {
	if job.UploadPath == "" {
		return
	}
	if err := os.Remove(job.UploadPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
		m.log.Warn("cannot delete an upload", "job", job.ID, "error", err)
	}
}

// cleanUploads deletes files left behind by a crash and those of old jobs that
// nobody retried. It holds m.mu so that no job is retried meanwhile.
func (m *Manager) cleanUploads(ctx context.Context) {
	m.mu.Lock()
	defer m.mu.Unlock()

	entries, err := os.ReadDir(m.uploadDir)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		m.log.Warn("cannot read the upload folder", "error", err)
		return
	}
	// All jobs are needed: a file of a job left out would look unused.
	all, err := m.store.Jobs(ctx, math.MaxInt32)
	if err != nil {
		m.log.Warn("cannot clean the upload folder", "error", err)
		return
	}
	jobByFile := make(map[string]store.Job)
	for _, job := range all {
		if job.UploadPath != "" {
			jobByFile[filepath.Base(job.UploadPath)] = job
		}
	}

	for _, entry := range entries {
		if !entry.Type().IsRegular() || !strings.HasPrefix(entry.Name(), UploadPrefix) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue // deleted meanwhile
		}
		unusedSince, maxAge := info.ModTime(), orphanAge
		if job, ok := jobByFile[entry.Name()]; ok {
			switch job.Status {
			case store.Queued, store.Running:
				continue
			case store.Failed, store.Interrupted:
				maxAge = retryPeriod
				if job.FinishedAt != nil {
					unusedSince = *job.FinishedAt
				}
			}
		}
		if time.Since(unusedSince) <= maxAge {
			continue
		}
		if err := os.Remove(filepath.Join(m.uploadDir, entry.Name())); err != nil {
			m.log.Warn("cannot delete an old upload", "file", entry.Name(), "error", err)
		}
	}
}
