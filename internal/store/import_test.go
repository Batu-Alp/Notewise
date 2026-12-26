package store

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Batu-Alp/Notewise/internal/notes"
	"github.com/Batu-Alp/Notewise/internal/transcript"
)

const (
	usageA = `{"time":"2026-12-26T12:00:00+03:00","label":"a","model":"m","input_tokens":10,"output_tokens":5,"cost_usd":0.25}` + "\n"
	usageB = `{"time":"2026-12-26T12:00:01.5+03:00","label":"b","model":"m","input_tokens":1,"output_tokens":2,"cost_usd":0.5,"error":"cut off"}` + "\n"
)

func noteText(title, channel, videoID, length string) string {
	return fmt.Sprintf("# %s\n\n**Kaynak:** [%s](https://www.youtube.com/watch?v=%s) (%s)  \n**Transcript:** whisper (tr)\n\n## Giriş\n",
		title, channel, videoID, length)
}

func writeFile(t *testing.T, text string, path ...string) string {
	t.Helper()
	name := filepath.Join(path...)
	must(t, os.MkdirAll(filepath.Dir(name), 0o755))
	must(t, os.WriteFile(name, []byte(text), 0o600))
	return name
}

func writeTranscript(t *testing.T, dir string, tr *transcript.Transcript) {
	t.Helper()
	data, err := json.Marshal(tr)
	must(t, err)
	writeFile(t, string(data), dir, "transcripts", tr.VideoID+"-1a.json")
}

func importAll(t *testing.T, s *Store, dir string) {
	t.Helper()
	skipped, err := s.Import(t.Context(), dir)
	if err != nil || len(skipped) > 0 {
		t.Fatalf("skipped %v, error %v", skipped, err)
	}
}

func count(t *testing.T, s *Store, table string) int {
	t.Helper()
	var n int
	must(t, s.db.QueryRow("SELECT count(*) FROM "+table).Scan(&n))
	return n
}

func TestImport(t *testing.T) {
	s, dir := openTest(t), filepath.Join(t.TempDir(), "eski veri")
	importAll(t, s, dir) // nothing there

	old := &transcript.Transcript{VideoID: "yw85ehdVWYg", Language: "tr", Source: transcript.Whisper,
		Segments: []transcript.Segment{{Start: 1, End: 2, Text: "ölçeklemek"}}}
	writeTranscript(t, dir, old)
	writeFile(t, "{", dir, "transcripts", "x.json.tmp")
	writeFile(t, usageA+usageB, dir, "usage.jsonl")
	text := noteText("Altyapıyı [ölçeklemek]", "Kanal [resmi] (TR)", "yw85ehdVWYg", "1:08:42")
	path, err := notes.Save(filepath.Join(dir, "notes"), &notes.Notes{Markdown: text}, "Altyapıyı ölçeklemek", "tr", notes.Normal)
	must(t, err)
	modified := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	must(t, os.Chtimes(path, modified, modified))
	writeFile(t, "my own text", dir, "notes", "todo.md")
	writeFile(t, "my own text", dir, "notes", "todo.en.short.md")

	for range 2 {
		importAll(t, s, dir)
		list, err := s.Notes(t.Context())
		must(t, err)
		if len(list) != 1 {
			t.Fatalf("got %d notes, want 1", len(list))
		}
		got, err := s.Note(t.Context(), list[0].ID)
		must(t, err)
		want := Note{
			ID: got.ID, Language: "tr", Detail: "normal", Transcript: transcript.Whisper, Markdown: text, Path: path, CreatedAt: modified,
			Video: Video{ID: "yw85ehdVWYg", Source: YouTube, Title: "Altyapıyı [ölçeklemek]", Channel: "Kanal [resmi] (TR)", Duration: 4122},
		}
		if got != want {
			t.Errorf("got %+v, want %+v", got, want)
		}
		u, err := s.Usage(t.Context(), time.Date(2026, 12, 1, 0, 0, 0, 0, istanbul))
		if want := (UsageSummary{Calls: 2, InputTokens: 11, OutputTokens: 7, CostUSD: 0.75}); err != nil || u != want {
			t.Errorf("got %+v, %v, want %+v", u, err, want)
		}
		if tr, err := s.LoadTranscript(t.Context(), "yw85ehdVWYg"); err != nil || tr == nil || tr.Segments[0].Text != "ölçeklemek" {
			t.Errorf("got transcript %+v, %v", tr, err)
		}
	}
}

func TestImportKeepsBetterData(t *testing.T) {
	s, dir := openTest(t), t.TempDir()
	known := Video{ID: "yw85ehdVWYg", Source: YouTube, Title: "Tam başlık", Duration: 522.7}
	must(t, s.UpsertVideo(t.Context(), known))
	saved := &transcript.Transcript{VideoID: known.ID, Language: "en", Source: transcript.HumanSubtitles,
		Segments: []transcript.Segment{{Text: "new"}}}
	must(t, s.SaveTranscript(t.Context(), saved))

	old := *saved
	old.Segments = []transcript.Segment{{Text: "old"}}
	writeTranscript(t, dir, &old)
	writeFile(t, noteText("Eski", "Kanal", known.ID, "8:42"), dir, "notes", "notes-eski.tr.normal.2.md")
	importAll(t, s, dir)

	known.Channel = "Kanal" // was unknown
	if v, err := s.Video(t.Context(), known.ID); err != nil || v != known {
		t.Errorf("got %+v, %v, want %+v", v, err, known)
	}
	if tr, err := s.LoadTranscript(t.Context(), known.ID); err != nil || tr.Segments[0].Text != "new" {
		t.Errorf("got transcript %+v, %v", tr, err)
	}
}

func TestImportUsageLines(t *testing.T) {
	s, dir := openTest(t), t.TempDir()
	for _, step := range []struct {
		log  string
		rows int
	}{
		{usageA + usageA, 2},                   // identical calls both count
		{usageA + usageA + usageB, 3},          // appended
		{usageA + usageA + usageB + usageA, 4}, // one more identical line
		{usageB, 4},                            // the file was replaced
		{strings.TrimSpace(usageB), 4},         // without a line end
	} {
		writeFile(t, step.log, dir, "usage.jsonl")
		for range 2 {
			importAll(t, s, dir)
			if n := count(t, s, "usage"); n != step.rows {
				t.Fatalf("got %d rows, want %d", n, step.rows)
			}
		}
	}
}

func TestImportNothingWithDamagedUsage(t *testing.T) {
	for _, line := range []string{`{"time":`, `{}`, `null`, "\n",
		`{"time":"2026-12-26T12:00:00Z","cost_usd":-1}`} {
		s, dir := openTest(t), t.TempDir()
		writeFile(t, usageA+line, dir, "usage.jsonl")
		writeFile(t, noteText("T", "C", "yw85ehdVWYg", "1:00"), dir, "notes", "notes-t.tr.short.md")
		skipped, err := s.Import(t.Context(), dir)
		if err == nil || !strings.Contains(err.Error(), "line 2") || skipped != nil {
			t.Errorf("%q: got %v, %v", line, skipped, err)
		}
		if count(t, s, "usage")+count(t, s, "notes")+count(t, s, "videos") != 0 {
			t.Errorf("%q: something was imported", line)
		}
	}
}

func TestImportRollsBack(t *testing.T) {
	s, dir := openTest(t), t.TempDir()
	writeFile(t, usageA, dir, "usage.jsonl")
	writeFile(t, noteText("T", "C", "yw85ehdVWYg", "1:00"), dir, "notes", "notes-t.tr.short.md")
	_, err := s.db.Exec("CREATE TRIGGER fail BEFORE INSERT ON notes BEGIN SELECT raise(ABORT, 'disk full'); END")
	must(t, err)
	if _, err := s.Import(t.Context(), dir); err == nil {
		t.Fatal("no error")
	}
	if count(t, s, "usage")+count(t, s, "note_files")+count(t, s, "videos") != 0 {
		t.Error("half of the import is left")
	}
	_, err = s.db.Exec("DROP TRIGGER fail")
	must(t, err)
	importAll(t, s, dir)
	if count(t, s, "usage") != 1 || count(t, s, "notes") != 1 {
		t.Error("the next import is not complete")
	}
}

func TestImportSkipsDamagedFiles(t *testing.T) {
	s, dir := openTest(t), t.TempDir()
	writeFile(t, `{"video_id"`, dir, "transcripts", "a.json")
	writeFile(t, `{}`, dir, "transcripts", "b.json")
	writeFile(t, `{"video_id":"c","source":"radio","segments":[{"text":"x"}]}`, dir, "transcripts", "c.json")
	writeFile(t, `{"video_id":"d","source":"whisper","segments":[{"text":"x"}]}`, dir, "transcripts", "d.json")
	damaged := writeFile(t, "# Only a title\n", dir, "notes", "notes-a.tr.short.md")
	writeFile(t, noteText("\xff", "C", "yw85ehdVWYg", "1:00"), dir, "notes", "notes-b.tr.short.md")
	writeFile(t, "\ufeff"+strings.ReplaceAll(noteText("T", "C", "yw85ehdVWYg", "1:00"), "\n", "\r\n"), dir, "notes", "notes-c.tr.short.md")

	skipped, err := s.Import(t.Context(), dir)
	must(t, err)
	if len(skipped) != 5 {
		t.Errorf("skipped %v", skipped)
	}
	if count(t, s, "transcripts") != 1 || count(t, s, "notes") != 1 {
		t.Error("the good files were not imported")
	}

	writeFile(t, noteText("Repaired", "C", "yw85ehdVWYg", "1:00"), damaged)
	skipped, err = s.Import(t.Context(), dir)
	must(t, err)
	if len(skipped) != 4 || count(t, s, "notes") != 2 {
		t.Errorf("the repaired note was not imported: %v", skipped)
	}
}

func TestImportDoesNotBringNotesBack(t *testing.T) {
	s, dir := openTest(t), t.TempDir()
	text := noteText("T", "C", "yw85ehdVWYg", "1:00")
	writeFile(t, text, dir, "notes", "notes-old.tr.normal.md")
	importAll(t, s, dir)

	n := testNote("yw85ehdVWYg")
	n.Path = writeFile(t, text, dir, "notes", "notes-new.tr.normal.md")
	_, err := s.CreateNote(t.Context(), n)
	must(t, err)
	importAll(t, s, dir)
	list, err := s.Notes(t.Context())
	must(t, err)
	if len(list) != 2 {
		t.Fatalf("got %d notes, want the old and the new one", len(list))
	}

	for _, n := range list {
		must(t, s.DeleteNote(t.Context(), n.ID))
		writeFile(t, "edited after it was deleted", n.Path)
	}
	importAll(t, s, dir)
	if n := count(t, s, "notes"); n != 0 {
		t.Errorf("%d deleted notes came back", n)
	}
}

// Another process can import a file between notes.Save and CreateNote.
func TestCreateNoteTakesOverImportedFile(t *testing.T) {
	s, dir := openTest(t), t.TempDir()
	n := testNote("yw85ehdVWYg")
	n.Markdown = noteText("T", "C", "yw85ehdVWYg", "1:00")
	n.Path = writeFile(t, n.Markdown, dir, "notes", "notes-t.tr.normal.md")
	importAll(t, s, dir)

	id, err := s.CreateNote(t.Context(), n)
	must(t, err)
	got, err := s.Note(t.Context(), id)
	must(t, err)
	if count(t, s, "notes") != 1 || got.Model != n.Model || got.CostUSD != n.CostUSD || !got.CreatedAt.Equal(n.CreatedAt) {
		t.Errorf("got %+v", got)
	}

	// A new note may use the name of a removed file again.
	n.Markdown += "different"
	again, err := s.CreateNote(t.Context(), n)
	must(t, err)
	if again == id {
		t.Error("the old note was replaced")
	}
}

func TestImportConcurrently(t *testing.T) {
	path, dir := testPath(t), t.TempDir()
	stores := []*Store{openAt(t, path), openAt(t, path)}
	writeFile(t, usageA+usageA, dir, "usage.jsonl")
	writeFile(t, noteText("T", "C", "yw85ehdVWYg", "1:00"), dir, "notes", "notes-t.tr.short.md")
	parallel(8, func(i int) {
		if _, err := stores[i%2].Import(context.Background(), dir); err != nil {
			t.Error(err)
		}
	})
	if count(t, stores[0], "usage") != 2 || count(t, stores[0], "notes") != 1 {
		t.Error("something was imported twice")
	}
}
