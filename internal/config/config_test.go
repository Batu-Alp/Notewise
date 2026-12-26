package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func write(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadMissingFileUsesDefaults(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "none.json"))
	if err != nil || !reflect.DeepEqual(cfg, Default()) {
		t.Errorf("got %+v, %v", cfg, err)
	}
}

func TestLoadKeepsDefaultsForMissingFields(t *testing.T) {
	cfg, err := Load(write(t, "config.json", `{"yt_dlp":{"path":"C:/tools/yt-dlp.exe"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.YtDlp.Path != "C:/tools/yt-dlp.exe" || cfg.YtDlp.JSRuntime != "node" || cfg.DataDir != "data" {
		t.Errorf("unexpected config: %+v", cfg)
	}
}

func TestLoadRejectsUnknownField(t *testing.T) {
	if _, err := Load(write(t, "config.json", `{"yt_dpl":{}}`)); err == nil {
		t.Error("expected an error for a misspelled field")
	}
}

func TestExampleMatchesDefaults(t *testing.T) {
	cfg, err := Load("../../config.example.json")
	if err != nil || !reflect.DeepEqual(cfg, Default()) {
		t.Errorf("config.example.json differs from the defaults: %+v, %v", cfg, err)
	}
}
