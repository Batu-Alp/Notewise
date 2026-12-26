package export

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Batu-Alp/Notewise/internal/config"
	"github.com/Batu-Alp/Notewise/internal/store"
)

func TestToObsidian(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "video-notes")
	e := New(config.Export{ObsidianDir: dir}, t.TempDir())
	note := store.Note{
		Language: "tr", Detail: "normal", Markdown: "# Işık\n",
		Video:     store.Video{ID: "yw85ehdVWYg", Source: store.YouTube, Title: `Işık: "hız" & #1`, Channel: "Kanal"},
		CreatedAt: time.Date(2026, 12, 26, 12, 0, 0, 0, time.Local),
	}
	save := func(want string) {
		t.Helper()
		path, err := e.ToObsidian(note)
		if err != nil || path != filepath.Join(dir, want) {
			t.Fatalf("got %q, %v, want %q", path, err, want)
		}
	}
	save("Işık hız & 1.md")
	save("Işık hız & 1.md") // the same note again
	const want = `---
title: "Işık: \"hız\" & #1"
source: "https://www.youtube.com/watch?v=yw85ehdVWYg"
channel: "Kanal"
language: "tr"
detail: "normal"
created: 2026-12-26
tags:
  - notewise
---

# Işık
`
	first := filepath.Join(dir, "Işık hız & 1.md")
	if got, _ := os.ReadFile(first); string(got) != want {
		t.Errorf("got %s", got)
	}

	// What the user wrote in Obsidian stays.
	if err := os.WriteFile(first, []byte("edited"), 0o600); err != nil {
		t.Fatal(err)
	}
	save("Işık hız & 1 (2).md")
	save("Işık hız & 1 (2).md")
	if got, _ := os.ReadFile(first); string(got) != "edited" {
		t.Errorf("the edited note became %s", got)
	}
}

func TestToObsidianNeedsAFolder(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "no", "vault")
	for _, dir := range []string{"", missing} {
		if _, err := New(config.Export{ObsidianDir: dir}, t.TempDir()).ToObsidian(store.Note{}); !errors.Is(err, ErrUnavailable) {
			t.Errorf("%q: got %v", dir, err)
		}
	}
	if _, err := os.Stat(filepath.Dir(missing)); err == nil {
		t.Error("created the folder above")
	}
}
