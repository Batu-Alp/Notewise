package notes

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/Batu-Alp/Notewise/internal/llm"
	"github.com/Batu-Alp/Notewise/internal/transcript"
	"github.com/Batu-Alp/Notewise/internal/youtube"
)

var languagePattern = regexp.MustCompile(`^[a-z]{2,3}$`)

// ParseLanguage checks a note language given by the user.
func ParseLanguage(s string) (string, error) {
	s = strings.ToLower(s)
	if !languagePattern.MatchString(s) {
		return "", fmt.Errorf("unknown language %q: use a code such as tr or en", s)
	}
	return s, nil
}

// Notes is a finished document.
type Notes struct {
	Markdown     string
	RemovedTimes int // timestamps dropped because they are not in the transcript
}

// Generator makes one logged and limited model call.
type Generator interface {
	Generate(ctx context.Context, label string, req llm.Request) (*llm.Response, llm.Entry, error)
}

// maxTokens leaves room for thinking on top of the longest notes.
const maxTokens = 32_000

// Write creates the notes. The entry describes the model call and is filled in
// even when the answer cannot be used.
func Write(ctx context.Context, g Generator, m *youtube.Metadata, t *transcript.Transcript, language string, detail Detail) (*Notes, llm.Entry, error) {
	response, entry, err := g.Generate(ctx, m.ID, llm.Request{
		System:    systemPrompt,
		Prompt:    buildPrompt(m, t, language, detail),
		MaxTokens: maxTokens,
	})
	if err != nil {
		return nil, entry, fmt.Errorf("write notes: %w", err)
	}
	markdown, removed, err := render(m, t, language, response.Text)
	if err != nil {
		return nil, entry, fmt.Errorf("write notes: %w", err)
	}
	return &Notes{Markdown: markdown, RemovedTimes: removed}, entry, nil
}

// Save writes the notes into dir and returns the path. An existing file is
// never replaced, because the user may have edited it.
func Save(dir string, n *Notes, title, language string, detail Detail) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name := fmt.Sprintf("%s.%s.%s", slug(title), language, detail)
	for i := 1; ; i++ {
		path := filepath.Join(dir, name+".md")
		if i > 1 {
			path = filepath.Join(dir, fmt.Sprintf("%s.%d.md", name, i))
		}
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = file.WriteString(n.Markdown)
		return path, errors.Join(err, file.Close())
	}
}

// slug makes a title safe for a file name.
func slug(title string) string {
	words := strings.FieldsFunc(strings.ToLower(title), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r)
	})
	runes := []rune(strings.Join(words, "-"))
	if len(runes) > 60 {
		runes = runes[:60]
	}
	if s := strings.Trim(string(runes), "-"); s != "" {
		return "notes-" + s
	}
	return "notes"
}
