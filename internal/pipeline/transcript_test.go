package pipeline

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Batu-Alp/Notewise/internal/store"
	"github.com/Batu-Alp/Notewise/internal/transcript"
	"github.com/Batu-Alp/Notewise/internal/whisper"
	"github.com/Batu-Alp/Notewise/internal/youtube"
)

type fakeDownloader struct {
	video       *youtube.Metadata
	subtitle    string
	subtitleErr error
	audioCalls  int
}

func (f *fakeDownloader) DownloadSubtitle(_ context.Context, _, _ string, _ bool, _, dir string) (string, error) {
	path := filepath.Join(dir, "subtitle.en.json3")
	return path, errors.Join(f.subtitleErr, os.WriteFile(path, []byte(f.subtitle), 0o600))
}

func (f *fakeDownloader) DownloadAudio(_ context.Context, _, dir string) (string, error) {
	f.audioCalls++
	path := filepath.Join(dir, "audio.webm")
	return path, os.WriteFile(path, []byte("audio"), 0o600)
}

func (f *fakeDownloader) Metadata(context.Context, string) (*youtube.Metadata, error) {
	return f.video, nil
}

// fakeStore keeps results in memory.
type fakeStore struct {
	videos      map[string]store.Video
	transcripts map[string]*transcript.Transcript
	notes       []store.Note
}

func (f *fakeStore) Video(_ context.Context, id string) (store.Video, error) {
	if v, ok := f.videos[id]; ok {
		return v, nil
	}
	return store.Video{}, store.ErrNotFound
}

func (f *fakeStore) UpsertVideo(_ context.Context, v store.Video) error {
	f.videos[v.ID] = v
	return nil
}

func (f *fakeStore) LoadTranscript(_ context.Context, id string) (*transcript.Transcript, error) {
	return f.transcripts[id], nil
}

func (f *fakeStore) SaveTranscript(_ context.Context, t *transcript.Transcript) error {
	f.transcripts[t.VideoID] = t
	return nil
}

func (f *fakeStore) CreateNote(ctx context.Context, n store.Note) (int64, error) {
	f.notes = append(f.notes, n)
	return int64(len(f.notes)), ctx.Err()
}

type fakeTranscriber struct {
	err      error
	language string
}

func (f *fakeTranscriber) Transcribe(_ context.Context, audio, _, language string, progress func(float64)) (*whisper.Result, error) {
	f.language = language
	if _, err := os.Stat(audio); err != nil {
		return nil, err
	}
	if f.err != nil {
		return nil, f.err
	}
	progress(1)
	return &whisper.Result{Language: "tr", Duration: 2, Segments: []transcript.Segment{{Start: 0, End: 2, Text: "merhaba"}}}, nil
}

func newPipeline(t *testing.T, d *fakeDownloader, tr *fakeTranscriber) *Pipeline {
	dir := t.TempDir()
	return &Pipeline{
		Downloader: d, Transcriber: tr,
		Store:    &fakeStore{videos: map[string]store.Video{}, transcripts: map[string]*transcript.Transcript{}},
		NotesDir: filepath.Join(dir, "notes"),
		TempDir:  filepath.Join(dir, "tmp"),
		Log:      t.Logf,
	}
}

func ignore(store.Stage, *int) {}

func assertNoTempFiles(t *testing.T, p *Pipeline) {
	t.Helper()
	if left, _ := filepath.Glob(filepath.Join(p.TempDir, "job-*")); len(left) > 0 {
		t.Errorf("temporary files were not deleted: %v", left)
	}
}

func englishVideo() *youtube.Metadata {
	return &youtube.Metadata{
		ID: "aaaaaaaaaaa", Language: "en", Duration: 60,
		AutomaticCaptions: map[string][]youtube.Track{"en-orig": {{Ext: "json3", URL: "https://example.com/?lang=en"}}},
	}
}

func subtitleFile(text string) string {
	return `{"events":[{"tStartMs":0,"dDurationMs":60000,"segs":[{"utf8":"` + text + `"}]}]}`
}

func TestTranscriptUsesSubtitles(t *testing.T) {
	d := &fakeDownloader{subtitle: subtitleFile(strings.Repeat("word ", 100))}
	p := newPipeline(t, d, &fakeTranscriber{})

	got, err := p.Transcript(t.Context(), englishVideo(), "", ignore)
	if err != nil {
		t.Fatal(err)
	}
	if got.Source != transcript.AutoCaptions || got.Language != "en" || d.audioCalls != 0 {
		t.Errorf("got %s (%s), %d audio downloads", got.Source, got.Language, d.audioCalls)
	}
	assertNoTempFiles(t, p)
}

func TestTranscriptFallsBackToWhisper(t *testing.T) {
	for name, d := range map[string]*fakeDownloader{
		"download fails":  {subtitleErr: errors.New("HTTP 429")},
		"too little text": {subtitle: subtitleFile("intro")},
		"damaged file":    {subtitle: "oops"},
	} {
		t.Run(name, func(t *testing.T) {
			p := newPipeline(t, d, &fakeTranscriber{})
			got, err := p.Transcript(t.Context(), englishVideo(), "", ignore)
			if err != nil {
				t.Fatal(err)
			}
			if got.Source != transcript.Whisper {
				t.Errorf("source = %s", got.Source)
			}
			assertNoTempFiles(t, p)
		})
	}
}

func TestTranscriptNeverTranscribesTwice(t *testing.T) {
	d, tr := &fakeDownloader{}, &fakeTranscriber{}
	p := newPipeline(t, d, tr)
	video := &youtube.Metadata{ID: "bbbbbbbbbbb", Language: "tr-TR", Duration: 60}

	for range 2 {
		if _, err := p.Transcript(t.Context(), video, "", ignore); err != nil {
			t.Fatal(err)
		}
	}
	if d.audioCalls != 1 {
		t.Errorf("audio downloaded %d times, want 1", d.audioCalls)
	}
	if tr.language != "tr" {
		t.Errorf("whisper language = %q, want tr", tr.language)
	}
}

func TestTranscriptDeletesAudioWhenWhisperFails(t *testing.T) {
	p := newPipeline(t, &fakeDownloader{}, &fakeTranscriber{err: errors.New("out of memory")})
	if _, err := p.Transcript(t.Context(), &youtube.Metadata{ID: "ccccccccccc"}, "", ignore); err == nil {
		t.Error("expected an error")
	}
	assertNoTempFiles(t, p)
}
