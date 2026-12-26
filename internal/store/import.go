package store

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Batu-Alp/Notewise/internal/llm"
	"github.com/Batu-Alp/Notewise/internal/transcript"
	"github.com/Batu-Alp/Notewise/internal/youtube"
)

// Import copies the files that the first version of Notewise wrote into the
// database: dataDir/transcripts/*.json, dataDir/usage.jsonl and
// dataDir/notes/*.md. The files stay in place. It is called on every start, so
// it does not import anything twice, nor bring back a deleted note.
//
// skipped lists damaged transcripts and notes that were left out. They are
// tried again on the next start. If err is not nil, nothing was imported. A
// damaged usage line is such an error, because skipping it would weaken the
// spending limit.
func (s *Store) Import(ctx context.Context, dataDir string) (skipped []error, err error) {
	// Read everything first, to hold the write lock only for a short time.
	usage, err := readUsage(filepath.Join(dataDir, "usage.jsonl"))
	if err != nil {
		return nil, fmt.Errorf("import: %w", err)
	}
	known, err := s.noteFiles(ctx)
	if err != nil {
		return nil, fmt.Errorf("import: %w", err)
	}
	transcripts, skipped := readFiles(filepath.Join(dataDir, "transcripts"), readTranscript)
	notes, skippedNotes := readFiles(filepath.Join(dataDir, "notes"), func(path string) (*Note, error) {
		if known[noteFileName(path)] {
			return nil, nil
		}
		return readNote(path)
	})

	err = s.write(ctx, func(tx *sql.Tx) error {
		for _, u := range usage {
			if _, err := insertUsage(ctx, tx, u.Entry, true, &u.key); err != nil {
				return fmt.Errorf("usage log: %w", err)
			}
		}
		for _, t := range transcripts {
			if err := insertTranscript(ctx, tx, t, "NOTHING"); err != nil {
				return err
			}
		}
		for _, n := range notes {
			added, err := markNoteFile(ctx, tx, n.Path)
			if err != nil {
				return err
			}
			if !added {
				continue // another process was faster
			}
			if err := addVideo(ctx, tx, n.Video); err != nil {
				return err
			}
			if _, err := insertNote(ctx, tx, *n); err != nil {
				return fmt.Errorf("%s: %w", n.Path, err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("import: %w", err)
	}
	return append(skipped, skippedNotes...), nil
}

// noteFiles returns the names of the files that must not be imported.
func (s *Store) noteFiles(ctx context.Context) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT name FROM note_files")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names[name] = true
	}
	return names, rows.Err()
}

type usageLine struct {
	llm.Entry
	key string
}

// readUsage reads the usage log. The key of a line is its hash and the number
// of the same lines up to it. So identical lines all count, but each only
// once, even when the first version adds more lines later.
func readUsage(path string) ([]usageLine, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var lines []usageLine
	count := map[[sha256.Size]byte]int{}
	number := 0
	for line := range bytes.Lines(data) {
		number++
		line = bytes.TrimSpace(line)
		var e llm.Entry
		err := json.Unmarshal(line, &e)
		if err == nil && (e.Time.IsZero() || e.CostUSD < 0 || e.InputTokens < 0 || e.OutputTokens < 0) {
			err = errors.New("the time is missing or a number is negative")
		}
		if err != nil {
			return nil, fmt.Errorf("usage log %s, line %d: %w", path, number, err)
		}
		hash := sha256.Sum256(line)
		count[hash]++
		lines = append(lines, usageLine{Entry: e, key: fmt.Sprintf("%x:%d", hash, count[hash])})
	}
	return lines, nil
}

// readFiles reads the files in dir, which does not have to exist. read returns
// nil for a file that is not meant for it.
func readFiles[T any](dir string, read func(path string) (*T, error)) (items []*T, skipped []error) {
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		skipped = append(skipped, err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		item, err := read(path)
		if err != nil {
			skipped = append(skipped, fmt.Errorf("%s was not imported: %w", path, err))
		} else if item != nil {
			items = append(items, item)
		}
	}
	return items, skipped
}

func readTranscript(path string) (*transcript.Transcript, error) {
	if filepath.Ext(path) != ".json" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var t transcript.Transcript
	if err := json.Unmarshal(data, &t); err != nil {
		return nil, err
	}
	if t.VideoID == "" || len(t.Segments) == 0 {
		return nil, errors.New("the video ID or the text is missing")
	}
	switch t.Source {
	case transcript.HumanSubtitles, transcript.AutoCaptions, transcript.Whisper:
		return &t, nil
	}
	return nil, fmt.Errorf("unknown source %q", t.Source)
}

var (
	// noteNamePattern matches the file names that the notes package chooses.
	noteNamePattern = regexp.MustCompile(`^notes(?:-[^.]+)?\.([a-z]{2,3})\.(short|normal|detailed)(?:\.\d+)?\.md$`)
	// noteHeaderPattern finds the title, the channel, the video ID and the
	// length. A channel can contain brackets.
	noteHeaderPattern = regexp.MustCompile(`^# (.*)\n\n\*\*[^*\n]+:\*\* \[(.*)\]\(` +
		regexp.QuoteMeta(youtube.WatchURL("")) + `([A-Za-z0-9_-]{11})\) \((\d+(?::\d{2}){1,2})\) *\n`)
)

// readNote returns nil for a file whose name is not that of a note.
func readNote(path string) (*Note, error) {
	name := noteNamePattern.FindStringSubmatch(filepath.Base(path))
	if name == nil {
		return nil, nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	video, err := parseNoteHeader(data)
	if err != nil {
		return nil, err
	}
	return &Note{
		Video: video, Language: name[1], Detail: name[2],
		Markdown: string(data), Path: path, CreatedAt: info.ModTime(),
	}, nil
}

func parseNoteHeader(data []byte) (Video, error) {
	if !utf8.Valid(data) {
		return Video{}, errors.New("the text is not UTF-8")
	}
	// An editor may have changed the line ends or added a byte order mark.
	text := strings.ReplaceAll(strings.TrimPrefix(string(data), "\ufeff"), "\r\n", "\n")
	header := noteHeaderPattern.FindStringSubmatch(text)
	if header == nil {
		return Video{}, errors.New("the header with the title and the video link is missing")
	}
	seconds := 0
	for part := range strings.SplitSeq(header[4], ":") {
		n, err := strconv.Atoi(part)
		if err != nil {
			return Video{}, err
		}
		seconds = seconds*60 + n
	}
	return Video{ID: header[3], Source: YouTube, Title: header[1], Channel: header[2], Duration: float64(seconds)}, nil
}
