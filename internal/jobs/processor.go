// Package jobs runs queued videos in the background, one at a time.
package jobs

import (
	"context"

	"github.com/Batu-Alp/Notewise/internal/store"
)

// Processor turns the video of a job into notes. It saves the note and returns
// its ID. When ctx is cancelled it stops its external programs, deletes its
// temporary files and returns an error wrapping ctx.Err().
type Processor interface {
	Process(ctx context.Context, job store.Job, report Report) (noteID int64, err error)
}

// Report receives progress. percent is nil when it is not known.
type Report func(stage store.Stage, percent *int)
