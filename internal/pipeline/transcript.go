// Package pipeline connects the steps from a video to its notes.
package pipeline

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/Batu-Alp/Notewise/internal/subtitle"
	"github.com/Batu-Alp/Notewise/internal/transcript"
	"github.com/Batu-Alp/Notewise/internal/youtube"
)

// errNoSubtitles means that the video has to be transcribed.
var errNoSubtitles = errors.New("no usable subtitles")

// Pipeline holds the tools the steps need.
type Pipeline struct {
	YouTube *youtube.Client
	Log     func(format string, args ...any) // progress messages
}

// Transcript returns the timestamped text of a video.
func (p *Pipeline) Transcript(ctx context.Context, m *youtube.Metadata) (*transcript.Transcript, error) {
	return p.fromSubtitles(ctx, m)
}

func (p *Pipeline) fromSubtitles(ctx context.Context, m *youtube.Metadata) (*transcript.Transcript, error) {
	choice, ok := subtitle.Choose(m)
	if !ok {
		return nil, errNoSubtitles
	}
	source := transcript.HumanSubtitles
	if choice.Auto {
		source = transcript.AutoCaptions
	}
	p.Log("Downloading %s (%s)", source, choice.Language())

	dir, err := os.MkdirTemp("", "notewise-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)

	path, err := p.YouTube.DownloadSubtitle(ctx, m.ID, choice.Key, choice.Auto, subtitle.Format, dir)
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
