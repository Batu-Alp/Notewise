// Package speech reads text aloud into an MP3 with Piper and ffmpeg.
package speech

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Batu-Alp/Notewise/internal/process"
)

// ErrNoVoice means that no voice is set for a language.
var ErrNoVoice = errors.New("there is no voice for this language: see speech.voices in config.json")

// pause is the silence after each sentence in seconds.
const pause = "0.35"

// Speaker runs Piper on the CPU, so it does not get in the way of Whisper.
type Speaker struct {
	Python  string            // Python executable that has piper-tts installed
	FFmpeg  string            // converts the sound to MP3
	Voices  map[string]string // .onnx file for each language code
	ListDir string            // folder of the pronunciation lists
	TempDir string
}

// Speaks reports whether there is a voice for a language.
func (s *Speaker) Speaks(language string) bool { return s.Voices[language] != "" }

// Speak writes the text as an MP3 to out. A file that is there is replaced only
// when the new one is complete.
func (s *Speaker) Speak(ctx context.Context, text, language, title, out string) error {
	if !s.Speaks(language) {
		return ErrNoVoice
	}
	list, err := pronunciation(s.ListDir, language)
	if err != nil {
		return err
	}
	if text, err = respell(text, list); err != nil {
		return err
	}
	for _, dir := range []string{s.TempDir, filepath.Dir(out)} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	dir, err := os.MkdirTemp(s.TempDir, "speech-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	input, wav, mp3 := filepath.Join(dir, "script.txt"), filepath.Join(dir, "speech.wav"), filepath.Join(dir, "speech.mp3")
	if err := os.WriteFile(input, []byte(text), 0o600); err != nil {
		return err
	}
	if err := run(ctx, "piper", s.Python, "-I", "-X", "utf8", "-W", "ignore", "-m", "piper",
		"--model", s.Voices[language], "--input-file", input, "--output-file", wav, "--sentence-silence", pause); err != nil {
		return err
	}
	if err := run(ctx, "ffmpeg", s.FFmpeg, "-nostdin", "-v", "error", "-i", wav,
		"-ac", "1", "-b:a", "64k", "-metadata", "title="+title, mp3); err != nil {
		return err
	}
	return os.Rename(mp3, out)
}

// RemoveLeftovers deletes the temporary files of a killed program.
func (s *Speaker) RemoveLeftovers() {
	dirs, _ := filepath.Glob(filepath.Join(s.TempDir, "speech-*"))
	for _, dir := range dirs {
		_ = os.RemoveAll(dir)
	}
}

func run(ctx context.Context, name, program string, args ...string) error {
	cmd := process.Command(ctx, program, args...)
	output, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		output = bytes.TrimSpace(output)
		return fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(string(output[bytes.LastIndexByte(output, '\n')+1:])))
	}
	return nil
}
