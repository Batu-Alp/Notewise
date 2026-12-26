package youtube

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Batu-Alp/Notewise/internal/process"
)

// Metadata is the part of yt-dlp's video information that Notewise uses.
type Metadata struct {
	ID                string             `json:"id"`
	Title             string             `json:"title"`
	Channel           string             `json:"channel"`
	Duration          float64            `json:"duration"` // seconds
	Language          string             `json:"language"` // empty when YouTube does not report it
	UploadDate        string             `json:"upload_date"`
	LiveStatus        string             `json:"live_status"`
	Chapters          []Chapter          `json:"chapters"`
	Subtitles         map[string][]Track `json:"subtitles"`          // written by people
	AutomaticCaptions map[string][]Track `json:"automatic_captions"` // speech recognition and its translations
	LocalFile         bool               `json:"-"`                  // a file of the user instead of a YouTube video
}

// Chapter is a section defined by the uploader.
type Chapter struct {
	Start float64 `json:"start_time"`
	Title string  `json:"title"`
}

// Track is one downloadable format of a subtitle language.
type Track struct {
	Ext  string `json:"ext"`
	URL  string `json:"url"`
	Name string `json:"name"`
}

// Client runs yt-dlp.
type Client struct {
	Path      string // yt-dlp executable
	JSRuntime string // JavaScript runtime yt-dlp uses for YouTube, for example "node"
}

// Metadata fetches the details of one video without downloading it.
func (c *Client) Metadata(ctx context.Context, id string) (*Metadata, error) {
	out, err := c.run(ctx, id, "--skip-download", "--dump-json")
	if err != nil {
		return nil, fmt.Errorf("fetch metadata: %w", err)
	}
	return parseMetadata(out, id)
}

func parseMetadata(data []byte, id string) (*Metadata, error) {
	var m Metadata
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("read metadata: %w", err)
	}
	if m.ID != id {
		return nil, fmt.Errorf("yt-dlp returned video %q instead of %q", m.ID, id)
	}
	switch m.LiveStatus {
	case "is_live", "is_upcoming", "post_live":
		return nil, errors.New("live streams are supported only after the recording is ready")
	}
	return &m, nil
}

// args builds the full argument list. User configuration is ignored so that a
// cookie setting there can never be picked up, and "--" keeps the URL from
// being read as an option.
func (c *Client) args(id string, extra ...string) []string {
	args := []string{
		"--ignore-config", "--no-cookies", "--no-cookies-from-browser",
		"--no-playlist", "--no-progress", "--encoding", "utf-8",
	}
	if c.JSRuntime != "" {
		args = append(args, "--js-runtimes", c.JSRuntime)
	}
	args = append(args, extra...)
	return append(args, "--", WatchURL(id))
}

func (c *Client) run(ctx context.Context, id string, extra ...string) ([]byte, error) {
	cmd := process.Command(ctx, c.Path, c.args(id, extra...)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if msg := errorLines(stderr.String()); msg != "" {
			return nil, fmt.Errorf("yt-dlp: %s", msg)
		}
		return nil, fmt.Errorf("yt-dlp: %w", err)
	}
	return stdout.Bytes(), nil
}

// errorLines keeps yt-dlp's own error messages and drops warnings.
func errorLines(stderr string) string {
	var lines []string
	for line := range strings.Lines(stderr) {
		if msg, ok := strings.CutPrefix(strings.TrimSpace(line), "ERROR: "); ok {
			lines = append(lines, msg)
		}
	}
	return strings.Join(lines, "; ")
}

// DownloadSubtitle saves one subtitle track into dir and returns its path.
func (c *Client) DownloadSubtitle(ctx context.Context, id, language string, auto bool, format, dir string) (string, error) {
	kind := "--write-subs"
	if auto {
		kind = "--write-auto-subs"
	}
	_, err := c.run(ctx, id, "--skip-download", kind,
		"--sub-langs", regexp.QuoteMeta(language), "--sub-format", format,
		"--paths", dir, "--output", "subtitle.%(ext)s")
	if err != nil {
		return "", fmt.Errorf("download subtitles: %w", err)
	}
	return singleFile(dir, "subtitle.*")
}

// singleFile returns the only file in dir that matches pattern.
func singleFile(dir, pattern string) (string, error) {
	files, err := filepath.Glob(filepath.Join(dir, pattern))
	if err != nil {
		return "", err
	}
	if len(files) != 1 {
		return "", fmt.Errorf("yt-dlp produced %d files, expected 1", len(files))
	}
	return files[0], nil
}

// DownloadAudio saves the audio track into dir and returns its path.
func (c *Client) DownloadAudio(ctx context.Context, id, dir string) (string, error) {
	_, err := c.run(ctx, id, "--format", "bestaudio/best",
		"--paths", dir, "--output", "audio.%(ext)s")
	if err != nil {
		return "", fmt.Errorf("download audio: %w", err)
	}
	return singleFile(dir, "audio.*")
}
