package pipeline

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/Batu-Alp/Notewise/internal/notes"
	"github.com/Batu-Alp/Notewise/internal/store"
	"github.com/Batu-Alp/Notewise/internal/youtube"
)

// Request asks for the notes of one video.
type Request struct {
	VideoID  string
	File     string // path of a local video; empty for YouTube
	Name     string // original name of the local video
	Language string
	Detail   notes.Detail
}

// Process turns a video into notes and saves them in the database and as a
// Markdown file. Only one process works on a video at a time.
func (p *Pipeline) Process(ctx context.Context, req Request, report Report) (store.Note, error) {
	held, err := lock(ctx, filepath.Join(p.TempDir, "notewise.lock"), func() { report(store.StageWaiting, nil) })
	if err != nil {
		return store.Note{}, err
	}
	defer held.Close()

	video, err := p.video(ctx, req, report)
	if err != nil {
		return store.Note{}, err
	}
	t, err := p.Transcript(ctx, video, req.File, report)
	if err != nil {
		return store.Note{}, err
	}
	report(store.StageWriting, nil)
	n, call, err := notes.Write(ctx, p.Generator, video, t, req.Language, req.Detail)
	if err != nil {
		return store.Note{}, err
	}
	if n.RemovedTimes > 0 {
		p.Log("Removed %d timestamps that are not in the transcript", n.RemovedTimes)
	}

	// The model has been paid for, so a late cancel must not lose the notes.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	path, err := notes.Save(p.NotesDir, n, video.Title, req.Language, req.Detail)
	if err != nil {
		return store.Note{}, err
	}
	note := store.Note{
		Video: store.Video{ID: video.ID}, Language: req.Language, Detail: string(req.Detail),
		Model: call.Model, Markdown: n.Markdown, Path: path,
		InputTokens: call.InputTokens, OutputTokens: call.OutputTokens, CostUSD: call.CostUSD,
	}
	if note.ID, err = p.Store.CreateNote(ctx, note); err != nil {
		return store.Note{}, fmt.Errorf("the notes are in %s but not in the database: %w", path, err)
	}
	return note, nil
}

// video returns the details of the requested video and saves them.
func (p *Pipeline) video(ctx context.Context, req Request, report Report) (*youtube.Metadata, error) {
	if req.File != "" {
		m := &youtube.Metadata{ID: req.VideoID, Title: req.Name, LocalFile: true}
		saved, err := p.Store.Video(ctx, req.VideoID)
		if err == nil {
			m.Duration = saved.Duration
		}
		return m, p.Store.UpsertVideo(ctx, store.Video{ID: m.ID, Source: store.File, Title: m.Title})
	}
	report(store.StageMetadata, nil)
	m, err := p.Downloader.Metadata(ctx, req.VideoID)
	if err != nil {
		return nil, err
	}
	return m, p.Store.UpsertVideo(ctx, store.Video{
		ID: m.ID, Source: store.YouTube, Title: m.Title, Channel: m.Channel, Duration: m.Duration,
	})
}

// checkFile gives a clear error when an upload was deleted.
func checkFile(path string) error {
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("the video file is no longer there: %w", err)
	}
	return nil
}

// FileID identifies a local video by its content.
func FileID(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return fmt.Sprintf("file-%x", hash.Sum(nil)[:8]), nil
}
