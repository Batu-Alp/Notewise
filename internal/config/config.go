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
	YtDlp   YtDlp   `json:"yt_dlp"`
	Whisper Whisper `json:"whisper"`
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

// Default returns settings that find every tool on PATH.
func Default() Config {
	return Config{
		DataDir: "data",
		YtDlp:   YtDlp{Path: "yt-dlp", JSRuntime: "node"},
		Whisper: Whisper{Python: "python", Model: "medium", Device: "cuda", ComputeType: "int8"},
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
