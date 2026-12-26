package pipeline

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

// tempPrefix starts the name of the temporary folder of a run.
const tempPrefix = "job-"

// errLocked means that another process holds the lock.
var errLocked = errors.New("locked by another process")

// lock waits until no other Notewise process works on a video. The operating
// system frees the lock when the process ends, even after a crash.
func lock(ctx context.Context, path string, waiting func()) (io.Closer, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	for first := true; ; first = false {
		held, err := tryLock(path)
		if err == nil {
			return held, nil
		}
		if !errors.Is(err, errLocked) {
			return nil, fmt.Errorf("lock %s: %w", path, err)
		}
		if first {
			waiting()
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

// RemoveLeftovers deletes the temporary folders of runs that were killed. It
// does nothing while another process works on a video.
func (p *Pipeline) RemoveLeftovers() error {
	dirs, err := filepath.Glob(filepath.Join(p.TempDir, tempPrefix+"*"))
	if err != nil || len(dirs) == 0 {
		return err
	}
	held, err := tryLock(p.lockPath())
	if errors.Is(err, errLocked) {
		return nil
	}
	if err != nil {
		return err
	}
	defer held.Close()
	var problems []error
	for _, dir := range dirs {
		problems = append(problems, os.RemoveAll(dir))
	}
	return errors.Join(problems...)
}

func (p *Pipeline) lockPath() string { return filepath.Join(p.TempDir, "notewise.lock") }
