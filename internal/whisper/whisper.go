// Package whisper transcribes audio with faster-whisper in a Python process.
package whisper

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Batu-Alp/Notewise/internal/process"
	"github.com/Batu-Alp/Notewise/internal/transcript"
	"github.com/Batu-Alp/Notewise/scripts"
)

// Runner starts the transcription script.
type Runner struct {
	Python      string // Python executable that has faster-whisper installed
	Model       string
	Device      string
	ComputeType string
	CacheDir    string // Hugging Face cache; empty uses the default location
}

// Result is the recognized speech of one file.
type Result struct {
	Language string
	Duration float64 // seconds
	Segments []transcript.Segment
}

// Transcribe returns the speech in an audio or video file. An empty language
// means that Whisper detects it. The script is kept in dir while it runs.
// progress receives values from 0 to 1, the first one when the model is loaded.
func (r *Runner) Transcribe(ctx context.Context, media, dir, language string, progress func(float64)) (*Result, error) {
	script := filepath.Join(dir, "transcribe.py")
	if err := os.WriteFile(script, scripts.Transcribe, 0o600); err != nil {
		return nil, err
	}
	defer os.Remove(script)

	cmd := process.Command(ctx, r.Python, "-I", "-X", "utf8", script,
		"--model", r.Model, "--device", r.Device, "--compute-type", r.ComputeType,
		"--language", language, "--", media)
	cmd.Env = os.Environ()
	if r.CacheDir != "" {
		cmd.Env = append(cmd.Env, "HF_HOME="+r.CacheDir)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start whisper: %w", err)
	}

	result, readErr := read(stdout, progress)
	if readErr != nil {
		// Let the process finish writing so that Wait reports the real cause.
		_, _ = io.Copy(io.Discard, stdout)
	}
	if err := cmd.Wait(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if msg := lastLine(stderr.String()); msg != "" {
			return nil, fmt.Errorf("whisper: %s", msg)
		}
		return nil, fmt.Errorf("whisper: %w", err)
	}
	return result, readErr
}

type message struct {
	Type     string  `json:"type"`
	Language string  `json:"language"`
	Duration float64 `json:"duration"`
	Start    float64 `json:"start"`
	End      float64 `json:"end"`
	Text     string  `json:"text"`
}

func read(r io.Reader, progress func(float64)) (*Result, error) {
	var result Result
	lines := bufio.NewScanner(r)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		var m message
		if err := json.Unmarshal(lines.Bytes(), &m); err != nil {
			return nil, fmt.Errorf("read whisper output: %w", err)
		}
		switch m.Type {
		case "info":
			result.Language, result.Duration = m.Language, m.Duration
			progress(0)
		case "segment":
			if text := transcript.CleanText(m.Text); text != "" {
				result.Segments = append(result.Segments, transcript.Segment{Start: m.Start, End: m.End, Text: text})
			}
			if result.Duration > 0 {
				progress(min(m.End/result.Duration, 1))
			}
		case "done":
			return &result, nil
		}
	}
	if err := lines.Err(); err != nil {
		return nil, fmt.Errorf("read whisper output: %w", err)
	}
	return nil, errors.New("whisper stopped before the end of the audio")
}

// lastLine returns the final line of a Python traceback, which holds the error.
func lastLine(s string) string {
	s = strings.TrimSpace(s)
	return strings.TrimSpace(s[strings.LastIndex(s, "\n")+1:])
}
