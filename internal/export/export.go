// Package export turns finished notes into other formats.
package export

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/Batu-Alp/Notewise/internal/config"
	"github.com/Batu-Alp/Notewise/internal/store"
)

// Format is a kind of export.
type Format string

const (
	Word Format = "docx"
	PDF  Format = "pdf"

	// Obsidian notes are saved in a folder and not returned as a file.
	Obsidian Format = "obsidian"
)

// ErrUnavailable means that a program or a setting for a format is missing.
var ErrUnavailable = errors.New("this export is not set up")

const (
	timeout    = 2 * time.Minute
	tempPrefix = "export-"
)

// Exporter converts one note at a time.
type Exporter struct {
	pandoc  string // empty when missing
	edge    string // empty when missing
	tempDir string

	obsidianDir string // empty when not set
	busy        chan struct{}
}

// New finds the programs. A missing one only turns off its formats. It also
// deletes what a killed export has left in tempDir.
func New(cfg config.Export, tempDir string) *Exporter {
	obsidianDir := cfg.ObsidianDir
	if path, err := filepath.Abs(obsidianDir); err == nil && obsidianDir != "" {
		obsidianDir = path
	}
	leftovers, _ := filepath.Glob(filepath.Join(tempDir, tempPrefix+"*"))
	for _, dir := range leftovers {
		_ = os.RemoveAll(dir)
	}
	removeOldProfiles()
	return &Exporter{pandoc: find(cfg.Pandoc), edge: findEdge(cfg.Edge), tempDir: tempDir, obsidianDir: obsidianDir, busy: make(chan struct{}, 1)}
}

func find(program string) string {
	path, err := exec.LookPath(program)
	if err != nil {
		return ""
	}
	if path, err = filepath.Abs(path); err != nil {
		return ""
	}
	return path
}

// Formats returns what can be exported here.
func (e *Exporter) Formats() []Format {
	formats := []Format{}
	if e.pandoc != "" {
		formats = append(formats, Word)
		if e.edge != "" {
			formats = append(formats, PDF)
		}
	}
	if e.obsidianDir != "" {
		formats = append(formats, Obsidian)
	}
	return formats
}

// File returns the note as a document of the given format.
func (e *Exporter) File(ctx context.Context, n store.Note, format Format) ([]byte, error) {
	convert := map[Format]func(context.Context, store.Note, string) ([]byte, error){
		Word: e.word,
		PDF:  e.pdf,
	}[format]
	if convert == nil {
		return nil, fmt.Errorf("unknown export format %q", format)
	}
	if e.pandoc == "" {
		return nil, fmt.Errorf("%w: Pandoc was not found, see export.pandoc in config.json", ErrUnavailable)
	}
	if format == PDF && e.edge == "" {
		return nil, fmt.Errorf("%w: Microsoft Edge was not found, see export.edge in config.json", ErrUnavailable)
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	select {
	case e.busy <- struct{}{}:
		defer func() { <-e.busy }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	tempDir, err := filepath.Abs(e.tempDir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(tempDir, 0o755); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(tempDir, tempPrefix+"*")
	if err != nil {
		return nil, err
	}
	defer removeAll(dir)
	return convert(ctx, n, dir)
}

// removeAll tries again, because Windows keeps the files of a program locked
// for a moment after it has ended.
func removeAll(dir string) {
	for range 20 {
		if os.RemoveAll(dir) == nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

var (
	// unsafeInNames are characters that Windows forbids in file names, or that
	// have a meaning in an Obsidian link.
	unsafeInNames = regexp.MustCompile(`[<>:"/\\|?*#^\[\]]+`)
	reservedName  = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[0-9]|lpt[0-9])(\..*)?$`)
)

const maxNameLength = 100

// BaseName makes a file name without extension from the title of a note.
func BaseName(n store.Note) string {
	name := unsafeInNames.ReplaceAllString(n.Video.Title, " ")
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, name)
	name = strings.Join(strings.Fields(name), " ")
	if runes := []rune(name); len(runes) > maxNameLength {
		name = string(runes[:maxNameLength])
	}
	name = strings.Trim(name, " .")
	if reservedName.MatchString(name) {
		name += "_"
		name = strings.Replace(name, ".", "_", 1)
	}
	return cmp.Or(name, "notes")
}
