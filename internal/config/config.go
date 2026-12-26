// Package config loads settings from config.json and secrets from .env.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// Config holds the settings a user can change in config.json.
type Config struct {
	DataDir string  `json:"data_dir"`
	Port    int     `json:"port"` // of the web interface, on this computer only
	Notes   Notes   `json:"notes"`
	LLM     LLM     `json:"llm"`
	YtDlp   YtDlp   `json:"yt_dlp"`
	Whisper Whisper `json:"whisper"`
	Export  Export  `json:"export"`
	Speech  Speech  `json:"speech"`
}

// Notes holds the defaults for the command-line options.
type Notes struct {
	Language string `json:"language"`
	Detail   string `json:"detail"`
}

// LLM selects the model that writes the notes.
type LLM struct {
	Provider        string  `json:"provider"` // "claude" or "ollama"
	Model           string  `json:"model"`
	Effort          string  `json:"effort"` // Claude only
	MonthlyLimitUSD float64 `json:"monthly_limit_usd"`
	Ollama          Ollama  `json:"ollama"`
}

// Ollama configures a local model.
type Ollama struct {
	URL           string `json:"url"`
	ContextTokens int64  `json:"context_tokens"`
}

// YtDlp configures the YouTube downloader.
type YtDlp struct {
	Path      string `json:"path"`
	JSRuntime string `json:"js_runtime"`
}

// Whisper configures speech recognition.
type Whisper struct {
	Python      string `json:"python"` // Python that has faster-whisper installed
	Model       string `json:"model"`
	Device      string `json:"device"`
	ComputeType string `json:"compute_type"`
	CacheDir    string `json:"cache_dir"` // empty uses the Hugging Face default
}

// Export configures how notes are turned into other formats.
type Export struct {
	ObsidianDir string `json:"obsidian_dir"` // a folder in a vault; empty turns this off
	Pandoc      string `json:"pandoc"`
	Edge        string `json:"edge"` // prints PDFs; empty looks in the usual folders
}

// Speech configures how notes are read aloud.
type Speech struct {
	Python string            `json:"python"` // Python that has piper-tts installed
	FFmpeg string            `json:"ffmpeg"`
	Voices map[string]string `json:"voices"` // Piper's .onnx file for each language code
}

// Default returns settings that find every tool on PATH.
func Default() Config {
	return Config{
		DataDir: "data",
		Port:    8765,
		Notes:   Notes{Language: "tr", Detail: "normal"},
		LLM: LLM{
			Provider: "claude", Model: "claude-haiku-5-5", Effort: "medium", MonthlyLimitUSD: 5,
			Ollama: Ollama{URL: "http://127.0.0.1:11434", ContextTokens: 32768},
		},
		YtDlp:   YtDlp{Path: "yt-dlp", JSRuntime: "node"},
		Whisper: Whisper{Python: "python", Model: "medium", Device: "cuda", ComputeType: "int8"},
		Export:  Export{Pandoc: "pandoc"},
		Speech:  Speech{Python: "python", FFmpeg: "ffmpeg", Voices: map[string]string{}},
	}
}

// Load reads path on top of the defaults. A missing file is not an error.
func Load(path string) (Config, error) {
	cfg := Default()
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	dec := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte("\ufeff"))))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return cfg, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}
