// Package pipeline connects the steps from a video to its notes.
package pipeline

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Batu-Alp/Notewise/internal/notes"
	"github.com/Batu-Alp/Notewise/internal/store"
	"github.com/Batu-Alp/Notewise/internal/subtitle"
	"github.com/Batu-Alp/Notewise/internal/transcript"
	"github.com/Batu-Alp/Notewise/internal/whisper"
	"github.com/Batu-Alp/Notewise/internal/youtube"
)

// errNoSubtitles means that the video has to be transcribed.
var errNoSubtitles = errors.New("no usable subtitles")

// Downloader fetches video details, subtitles and audio.
type Downloader interface {
	Metadata(ctx context.Context, id string) (*youtube.Metadata, error)
	DownloadSubtitle(ctx context.Context, id, language string, auto bool, format, dir string) (string, error)
	DownloadAudio(ctx context.Context, id, dir string) (string, error)
}

// Transcriber turns the speech in an audio or video file into text. It may put
// temporary files into dir.
type Transcriber interface {
	Transcribe(ctx context.Context, media, dir, language string, progress func(float64)) (*whisper.Result, error)
}

// Store keeps the results.
type Store interface {
	Video(ctx context.Context, id string) (store.Video, error)
	UpsertVideo(ctx context.Context, v store.Video) error
	LoadTranscript(ctx context.Context, videoID string) (*transcript.Transcript, error)
	SaveTranscript(ctx context.Context, t *transcript.Transcript) error
	CreateNote(ctx context.Context, n store.Note) (int64, error)
}

// Report receives progress. percent is nil when it is not known.
type Report func(stage store.Stage, percent *int)

// Pipeline holds the tools the steps need.
type Pipeline struct {
	Downloader  Downloader
	Transcriber Transcriber
	Generator   notes.Generator
	Store       Store
	NotesDir    string                           // for the Markdown files
	TempDir     string                           // holds audio while it is transcribed
	Log         func(format string, args ...any) // details that are not progress
}

// Transcript returns the timestamped text of a video. It uses the saved
// transcript, then subtitles, then speech recognition. file is the path of a
// local video and empty for YouTube.
func (p *Pipeline) Transcript(ctx context.Context, m *youtube.Metadata, file string, report Report) (*transcript.Transcript, error) {
	saved, err := p.Store.LoadTranscript(ctx, m.ID)
	if err != nil {
		return nil, err
	}
	if saved != nil {
		p.Log("Using the saved transcript (%s)", saved.Source)
		return saved, nil
	}

	p.removeOldTempDirs()
	if err := os.MkdirAll(p.TempDir, 0o755); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(p.TempDir, "job-")
	if err != nil {
		return nil, err
	}
	defer func() {
		if err := os.RemoveAll(dir); err != nil {
			p.Log("Could not delete temporary files: %v", err)
		}
	}()

	var t *transcript.Transcript
	if file != "" {
		if err = checkFile(file); err == nil {
			t, err = p.fromMedia(ctx, m, file, dir, report)
		}
	} else if t, err = p.fromSubtitles(ctx, m, dir, report); err != nil && ctx.Err() == nil {
		p.Log("Transcribing the audio instead of using subtitles: %v", err)
		t, err = p.fromAudio(ctx, m, dir, report)
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, err
	}
	return t, p.Store.SaveTranscript(ctx, t)
}

func (p *Pipeline) fromSubtitles(ctx context.Context, m *youtube.Metadata, dir string, report Report) (*transcript.Transcript, error) {
	choice, ok := subtitle.Choose(m)
	if !ok {
		return nil, errNoSubtitles
	}
	source := transcript.HumanSubtitles
	if choice.Auto {
		source = transcript.AutoCaptions
	}
	report(store.StageSubtitles, nil)
	p.Log("Using %s (%s)", source, choice.Language())

	path, err := p.Downloader.DownloadSubtitle(ctx, m.ID, choice.Key, choice.Auto, subtitle.Format, dir)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	segments, err := subtitle.Parse(data)
	if err != nil {
		return nil, err
	}
	if !transcript.IsUsable(segments, m.Duration) {
		return nil, fmt.Errorf("%w: they cover too little of the video", errNoSubtitles)
	}
	return &transcript.Transcript{
		VideoID: m.ID, Language: choice.Language(), Source: source, Segments: segments,
	}, nil
}

func (p *Pipeline) fromAudio(ctx context.Context, m *youtube.Metadata, dir string, report Report) (*transcript.Transcript, error) {
	report(store.StageAudio, nil)
	audio, err := p.Downloader.DownloadAudio(ctx, m.ID, dir)
	if err != nil {
		return nil, err
	}
	return p.fromMedia(ctx, m, audio, dir, report)
}

// fromMedia recognizes the speech in an audio or video file.
func (p *Pipeline) fromMedia(ctx context.Context, m *youtube.Metadata, path, dir string, report Report) (*transcript.Transcript, error) {
	report(store.StageLoadingModel, nil)
	reported := -1
	language, _, _ := strings.Cut(m.Language, "-")
	result, err := p.Transcriber.Transcribe(ctx, path, dir, language, func(done float64) {
		if percent := int(done * 100); percent > reported {
			reported = percent
			report(store.StageTranscribing, &percent)
		}
	})
	if err != nil {
		return nil, err
	}
	if len(result.Segments) == 0 {
		return nil, errors.New("no speech found in the video")
	}
	if m.LocalFile {
		m.Duration = result.Duration
		if err := p.Store.UpsertVideo(ctx, store.Video{ID: m.ID, Source: store.File, Title: m.Title, Duration: m.Duration}); err != nil {
			return nil, err
		}
	}
	return &transcript.Transcript{
		VideoID: m.ID, Language: result.Language, Source: transcript.Whisper, Segments: result.Segments,
	}, nil
}

// removeOldTempDirs deletes audio left behind by a run that was killed.
func (p *Pipeline) removeOldTempDirs() {
	dirs, _ := filepath.Glob(filepath.Join(p.TempDir, "job-*"))
	for _, dir := range dirs {
		if info, err := os.Stat(dir); err == nil && time.Since(info.ModTime()) > 24*time.Hour {
			_ = os.RemoveAll(dir)
		}
	}
}
