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

	"github.com/Batu-Alp/Notewise/internal/subtitle"
	"github.com/Batu-Alp/Notewise/internal/transcript"
	"github.com/Batu-Alp/Notewise/internal/whisper"
	"github.com/Batu-Alp/Notewise/internal/youtube"
)

// errNoSubtitles means that the video has to be transcribed.
var errNoSubtitles = errors.New("no usable subtitles")

// Downloader fetches subtitles and audio.
type Downloader interface {
	DownloadSubtitle(ctx context.Context, id, language string, auto bool, format, dir string) (string, error)
	DownloadAudio(ctx context.Context, id, dir string) (string, error)
}

// Transcriber turns audio into text.
type Transcriber interface {
	Transcribe(ctx context.Context, audio, language string, progress func(float64)) (*whisper.Result, error)
}

// Pipeline holds the tools the steps need.
type Pipeline struct {
	Downloader  Downloader
	Transcriber Transcriber
	Transcripts transcript.Store
	TempDir     string                           // holds audio while it is transcribed
	Log         func(format string, args ...any) // progress messages
}

// Transcript returns the timestamped text of a video. It uses the saved
// transcript, then subtitles, then speech recognition.
func (p *Pipeline) Transcript(ctx context.Context, m *youtube.Metadata) (*transcript.Transcript, error) {
	saved, err := p.Transcripts.Load(m.ID)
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

	t, err := p.fromSubtitles(ctx, m, dir)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		p.Log("Transcribing the audio instead of using subtitles: %v", err)
		if t, err = p.fromAudio(ctx, m, dir); err != nil {
			return nil, err
		}
	}
	return t, p.Transcripts.Save(t)
}

func (p *Pipeline) fromSubtitles(ctx context.Context, m *youtube.Metadata, dir string) (*transcript.Transcript, error) {
	choice, ok := subtitle.Choose(m)
	if !ok {
		return nil, errNoSubtitles
	}
	source := transcript.HumanSubtitles
	if choice.Auto {
		source = transcript.AutoCaptions
	}
	p.Log("Downloading %s (%s)", source, choice.Language())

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

func (p *Pipeline) fromAudio(ctx context.Context, m *youtube.Metadata, dir string) (*transcript.Transcript, error) {
	p.Log("Downloading audio")
	audio, err := p.Downloader.DownloadAudio(ctx, m.ID, dir)
	if err != nil {
		return nil, err
	}

	p.Log("Loading Whisper (the first load can take over 5 minutes)")
	reported := -1
	language, _, _ := strings.Cut(m.Language, "-")
	result, err := p.Transcriber.Transcribe(ctx, audio, language, func(done float64) {
		if percent := int(done*10) * 10; percent > reported {
			reported = percent
			p.Log("Transcribing: %d%%", percent)
		}
	})
	if err != nil {
		return nil, err
	}
	if len(result.Segments) == 0 {
		return nil, errors.New("no speech found in the video")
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
