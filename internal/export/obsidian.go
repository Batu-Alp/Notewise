package export

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Batu-Alp/Notewise/internal/store"
	"github.com/Batu-Alp/Notewise/internal/youtube"
)

const maxCopies = 100

// ToObsidian saves the note in the configured folder and returns its path. It
// never changes a file that is there: the same note is not saved twice, and a
// different one gets a number.
func (e *Exporter) ToObsidian(n store.Note) (string, error) {
	if e.obsidianDir == "" {
		return "", fmt.Errorf("%w: set export.obsidian_dir in config.json", ErrUnavailable)
	}
	// Only the last folder is created. A misspelled path must not start a new
	// vault somewhere else.
	if err := os.Mkdir(e.obsidianDir, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
		return "", fmt.Errorf("%w: cannot create %s: the folder above it must exist", ErrUnavailable, e.obsidianDir)
	}
	content := []byte(frontmatter(n) + n.Markdown)
	base := BaseName(n)
	for i := 1; i <= maxCopies; i++ {
		name := base + ".md"
		if i > 1 {
			name = fmt.Sprintf("%s (%d).md", base, i)
		}
		path := filepath.Join(e.obsidianDir, name)
		err := writeNew(path, content)
		if err == nil {
			return path, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", err
		}
		if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, content) {
			return path, nil
		}
	}
	return "", fmt.Errorf("there are already %d notes named %q", maxCopies, base)
}

// writeNew fails if the file exists.
func writeNew(path string, content []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = file.Write(content)
	if err = errors.Join(err, file.Close()); err != nil {
		os.Remove(path) // half a note
	}
	return err
}

// frontmatter returns the properties that Obsidian shows above a note.
func frontmatter(n store.Note) string {
	var b strings.Builder
	b.WriteString("---\n")
	add := func(key, value string) {
		if value != "" {
			fmt.Fprintf(&b, "%s: %s\n", key, quote(value))
		}
	}
	add("title", n.Video.Title)
	if n.Video.Source == store.YouTube {
		add("source", youtube.WatchURL(n.Video.ID))
	}
	add("channel", n.Video.Channel)
	add("language", n.Language)
	add("detail", n.Detail)
	fmt.Fprintf(&b, "created: %s\n", n.CreatedAt.Local().Format("2006-01-02"))
	b.WriteString("tags:\n  - notewise\n---\n\n")
	return b.String()
}

// quote writes a JSON string, which is also a valid YAML string.
func quote(s string) string {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s) // a string always encodes
	return strings.TrimSpace(b.String())
}
