package notes

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Batu-Alp/Notewise/internal/llm"
	"github.com/Batu-Alp/Notewise/internal/transcript"
	"github.com/Batu-Alp/Notewise/internal/youtube"
)

var (
	video = &youtube.Metadata{ID: "aaaaaaaaaaa", Title: "Docker  basics", Channel: "Dev", Duration: 3700}
	text  = &transcript.Transcript{Source: transcript.AutoCaptions, Language: "en", Segments: []transcript.Segment{
		{Start: 0.4, End: 5, Text: "welcome"}, {Start: 5, End: 9, Text: "to docker"},
		{Start: 65.9, End: 70, Text: "images"}, {Start: 3605, End: 3610, Text: "bye"},
	}}
)

type fakeGenerator struct {
	answer string
	req    llm.Request
}

func (f *fakeGenerator) Generate(_ context.Context, _ string, req llm.Request) (*llm.Response, llm.Entry, error) {
	f.req = req
	return &llm.Response{Text: f.answer}, llm.Entry{}, nil
}

func TestWrite(t *testing.T) {
	g := &fakeGenerator{answer: "```markdown\n# Docker\n## Özet\nKısa.\n\n## [1:05] Images\n- Point [1:00:05]\n```"}
	n, _, err := Write(t.Context(), g, video, text, "tr", Normal)
	if err != nil {
		t.Fatal(err)
	}
	want := `# Docker basics

**Kaynak:** [Dev](https://www.youtube.com/watch?v=aaaaaaaaaaa) (1:01:40)  
**Transcript:** auto captions (en)

## Özet
Kısa.

## Images ([1:05](https://www.youtube.com/watch?v=aaaaaaaaaaa&t=65s))
- Point [1:00:05](https://www.youtube.com/watch?v=aaaaaaaaaaa&t=3605s)
`
	if n.Markdown != want || n.RemovedTimes != 0 {
		t.Errorf("removed %d, got:\n%s", n.RemovedTimes, n.Markdown)
	}
	for _, part := range []string{
		"[0:00] welcome to docker\n[1:05] images\n[1:00:05] bye", "Write the notes in Turkish. Keep technical terms in English", "## Özet", "Detail level: normal",
	} {
		if !strings.Contains(g.req.Prompt, part) {
			t.Errorf("prompt does not contain %q:\n%s", part, g.req.Prompt)
		}
	}
}

func TestWriteRejectsAnswerWithoutSections(t *testing.T) {
	g := &fakeGenerator{answer: "Sorry, I cannot help."}
	if _, _, err := Write(t.Context(), g, video, text, "en", Short); err == nil {
		t.Error("expected an error")
	}
}

func TestPromptForEveryDetailAndLanguage(t *testing.T) {
	for _, language := range []string{"en", "tr", "de"} {
		for _, detail := range []Detail{Short, Normal, Detailed} {
			prompt := buildPrompt(video, text, language, detail)
			if strings.Contains(prompt, "%!") {
				t.Errorf("%s/%s: broken format in prompt", language, detail)
			}
			if got := strings.Contains(prompt, "Keep technical terms in English"); got != (language != "en") {
				t.Errorf("%s: English terms rule present = %v", language, got)
			}
		}
	}
}

func TestLinkTimes(t *testing.T) {
	withChapter := *video
	withChapter.Chapters = []youtube.Chapter{{Start: 0}, {Start: 186}}
	known := knownTimes(&withChapter, text)
	const link = "[1:05](https://www.youtube.com/watch?v=aaaaaaaaaaa&t=65s)"
	tests := []struct {
		name, in, want string
		removed        int
	}{
		{"known time", "a [1:05] b", "a " + link + " b", 0},
		{"chapter between blocks", "## [3:06] Topic", "## Topic ([3:06](https://www.youtube.com/watch?v=aaaaaaaaaaa&t=186s))", 0},
		{"leading zero", "[01:05]", link, 0},
		{"minutes above an hour", "[60:05]", "[1:00:05](https://www.youtube.com/watch?v=aaaaaaaaaaa&t=3605s)", 0},
		{"link written by the model", "[1:05](https://evil.example)", link, 0},
		{"invented time", "- point [2:22]", "- point", 1},
		{"invented time in heading", "## [2:22] Topic", "## Topic", 1},
		{"time already behind the title", "## Topic ([1:05])", "## Topic (" + link + ")", 0},
		{"heading in a code block", "```\n## [1:05] a\n```", "```\n## [1:05] a\n```", 0},
		{"inline code", "`a[1:05]`", "`a[1:05]`", 0},
		{"code block", "```\na[1:05]\n```", "```\na[1:05]\n```", 0},
		{"checkbox", "- [ ] try", "- [ ] try", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, removed := linkTimes(tt.in, video, known)
			if got != tt.want || removed != tt.removed {
				t.Errorf("got %q (%d removed), want %q (%d removed)", got, removed, tt.want, tt.removed)
			}
		})
	}
}

func TestLocalFileHasNoLinks(t *testing.T) {
	file := &youtube.Metadata{ID: "file-0123456789abcdef", Title: "ders 1.mp4", Duration: 3700, LocalFile: true}
	g := &fakeGenerator{answer: "## [1:05] Images\n- [1:00:05] Point [2:22]"}
	n, _, err := Write(t.Context(), g, file, text, "tr", Normal)
	if err != nil {
		t.Fatal(err)
	}
	want := `# ders 1.mp4

**Kaynak:** ders 1.mp4 (1:01:40)  
**Transcript:** auto captions (en)

## Images (1:05)
- (1:00:05) Point
`
	if n.Markdown != want || n.RemovedTimes != 1 {
		t.Errorf("removed %d, got:\n%s", n.RemovedTimes, n.Markdown)
	}
}

func TestSaveNeverOverwrites(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "notes")
	first, err := Save(dir, &Notes{Markdown: "one"}, `CON: "Go" <vs> Çay?`, "tr", Short)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Save(dir, &Notes{Markdown: "two"}, `CON: "Go" <vs> Çay?`, "tr", Short)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(first) != "notes-con-go-vs-çay.tr.short.md" || first == second {
		t.Errorf("paths: %q, %q", first, second)
	}
	if data, _ := os.ReadFile(first); string(data) != "one" {
		t.Errorf("first file changed to %q", data)
	}
}

func TestParseOptions(t *testing.T) {
	if got, err := ParseLanguage("TR"); err != nil || got != "tr" {
		t.Errorf("got %q, %v", got, err)
	}
	if _, err := ParseLanguage("turkish please"); err == nil {
		t.Error("expected an error for a bad language")
	}
	if _, err := ParseDetail("huge"); err == nil {
		t.Error("expected an error for a bad detail level")
	}
}
