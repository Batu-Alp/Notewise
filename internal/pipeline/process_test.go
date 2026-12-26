package pipeline

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Batu-Alp/Notewise/internal/llm"
	"github.com/Batu-Alp/Notewise/internal/notes"
	"github.com/Batu-Alp/Notewise/internal/store"
)

type fakeGenerator struct {
	during func()
}

func (f fakeGenerator) Generate(context.Context, string, llm.Request) (*llm.Response, llm.Entry, error) {
	if f.during != nil {
		f.during()
	}
	return &llm.Response{Text: "## [0:00] Start\n- text"}, llm.Entry{Model: "fake", CostUSD: 0.5}, nil
}

func TestProcessYouTube(t *testing.T) {
	video := englishVideo()
	video.Title = "Go"
	p := newPipeline(t, &fakeDownloader{video: video, subtitle: subtitleFile(strings.Repeat("word ", 100))}, &fakeTranscriber{})
	p.Generator = fakeGenerator{}

	var stages []store.Stage
	note, err := p.Process(t.Context(), Request{VideoID: video.ID, Language: "tr", Detail: notes.Normal},
		func(s store.Stage, _ *int) { stages = append(stages, s) })
	if err != nil {
		t.Fatal(err)
	}
	if want := []store.Stage{store.StageMetadata, store.StageSubtitles, store.StageWriting}; !slices.Equal(stages, want) {
		t.Errorf("stages = %v, want %v", stages, want)
	}
	if note.ID != 1 || note.Model != "fake" || note.CostUSD != 0.5 {
		t.Errorf("note = %+v", note)
	}
	if data, _ := os.ReadFile(note.Path); string(data) != note.Markdown || note.Markdown == "" {
		t.Errorf("file holds %q", data)
	}
}

func TestProcessLocalFile(t *testing.T) {
	d := &fakeDownloader{}
	p := newPipeline(t, d, &fakeTranscriber{})
	p.Generator = fakeGenerator{}
	file := filepath.Join(t.TempDir(), "upload.mp4")
	if err := os.WriteFile(file, []byte("video"), 0o600); err != nil {
		t.Fatal(err)
	}
	req := Request{VideoID: "file-0123456789abcdef", File: file, Name: "ders.mp4", Language: "tr", Detail: notes.Short}

	var stages []store.Stage
	report := func(s store.Stage, _ *int) { stages = append(stages, s) }
	first, err := p.Process(t.Context(), req, report)
	if err != nil {
		t.Fatal(err)
	}
	if want := []store.Stage{store.StageLoadingModel, store.StageTranscribing, store.StageWriting}; !slices.Equal(stages, want) {
		t.Errorf("stages = %v, want %v", stages, want)
	}
	if d.audioCalls != 0 || !strings.Contains(first.Markdown, "ders.mp4 (0:02)") {
		t.Errorf("%d downloads, notes:\n%s", d.audioCalls, first.Markdown)
	}

	// The saved transcript is enough once the upload is gone.
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	second, err := p.Process(t.Context(), req, ignore)
	if err != nil || second.Markdown != first.Markdown {
		t.Errorf("second run: %v\n%s", err, second.Markdown)
	}
}

func TestProcessKeepsPaidNotesWhenCancelledLate(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	video := englishVideo()
	p := newPipeline(t, &fakeDownloader{video: video}, &fakeTranscriber{})
	p.Generator = fakeGenerator{during: cancel}
	if note, err := p.Process(ctx, Request{VideoID: video.ID, Language: "tr", Detail: notes.Short}, ignore); err != nil || note.ID != 1 {
		t.Errorf("got %+v, %v", note, err)
	}
}

func TestLockIsExclusive(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tmp", "notewise.lock")
	first, err := lock(t.Context(), path, func() {})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	if _, err := lock(ctx, path, cancel); !errors.Is(err, context.Canceled) {
		t.Errorf("second lock: %v", err)
	}
	first.Close()
	again, err := lock(t.Context(), path, func() { t.Error("lock was not freed") })
	if err != nil {
		t.Fatal(err)
	}
	again.Close()
}

func TestRemoveLeftovers(t *testing.T) {
	p := &Pipeline{TempDir: t.TempDir()}
	left := filepath.Join(p.TempDir, tempPrefix+"1")
	upload := filepath.Join(p.TempDir, "uploads", "upload-1.mp4")
	for _, path := range []string{filepath.Join(left, "audio.webm"), upload} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	exists := func(path string) bool { _, err := os.Stat(path); return err == nil }

	held, err := tryLock(p.lockPath())
	if err != nil {
		t.Fatal(err)
	}
	if err := p.RemoveLeftovers(); err != nil || !exists(left) {
		t.Errorf("deleted the files of a running process (error %v)", err)
	}
	held.Close()
	if err := p.RemoveLeftovers(); err != nil || exists(left) || !exists(upload) {
		t.Errorf("error %v, leftover there: %v, upload there: %v", err, exists(left), exists(upload))
	}
}
