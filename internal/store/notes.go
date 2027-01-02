package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/Batu-Alp/Notewise/internal/transcript"
)

// Video returns one video or ErrNotFound.
func (s *Store) Video(ctx context.Context, id string) (Video, error) {
	var v Video
	err := s.db.QueryRowContext(ctx, "SELECT id, source, title, channel, duration FROM videos WHERE id = ?", id).
		Scan(&v.ID, &v.Source, &v.Title, &v.Channel, &v.Duration)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	if err != nil {
		return Video{}, fmt.Errorf("video %q: %w", id, err)
	}
	return v, nil
}

// UpsertVideo saves the details of a video. Empty details do not replace known
// ones.
func (s *Store) UpsertVideo(ctx context.Context, v Video) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO videos (id, source, title, channel, duration) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET
			source   = excluded.source,
			title    = iif(excluded.title <> '', excluded.title, title),
			channel  = iif(excluded.channel <> '', excluded.channel, channel),
			duration = iif(excluded.duration > 0, excluded.duration, duration)`,
		v.ID, v.Source, v.Title, v.Channel, v.Duration)
	if err != nil {
		return fmt.Errorf("save video %q: %w", v.ID, err)
	}
	return nil
}

// addVideo adds a video, or fills in the details that are still unknown.
func addVideo(ctx context.Context, tx *sql.Tx, v Video) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO videos (id, source, title, channel, duration) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET
			title    = iif(title <> '', title, excluded.title),
			channel  = iif(channel <> '', channel, excluded.channel),
			duration = iif(duration > 0, duration, excluded.duration)`,
		v.ID, v.Source, v.Title, v.Channel, v.Duration)
	if err != nil {
		return fmt.Errorf("add video %q: %w", v.ID, err)
	}
	return nil
}

// sourceOf recognizes files by the "file-" prefix. A YouTube ID can start like
// that too, but it always has 11 characters.
func sourceOf(videoID string) VideoSource {
	if strings.HasPrefix(videoID, "file-") && len(videoID) != 11 {
		return File
	}
	return YouTube
}

// LoadTranscript returns the saved transcript of a video, or nil if there is none.
func (s *Store) LoadTranscript(ctx context.Context, videoID string) (*transcript.Transcript, error) {
	t := transcript.Transcript{VideoID: videoID}
	var segments []byte
	err := s.db.QueryRowContext(ctx, "SELECT language, source, segments FROM transcripts WHERE video_id = ?", videoID).
		Scan(&t.Language, &t.Source, &segments)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err == nil {
		err = json.Unmarshal(segments, &t.Segments)
	}
	if err != nil {
		return nil, fmt.Errorf("load transcript of %q: %w", videoID, err)
	}
	return &t, nil
}

// SaveTranscript saves or replaces a transcript. The video does not have to
// be saved before.
func (s *Store) SaveTranscript(ctx context.Context, t *transcript.Transcript) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		return insertTranscript(ctx, tx, t, `UPDATE SET
			language = excluded.language, source = excluded.source, segments = excluded.segments`)
	})
}

// insertTranscript runs onConflict when the video already has a transcript.
func insertTranscript(ctx context.Context, tx *sql.Tx, t *transcript.Transcript, onConflict string) error {
	if err := addVideo(ctx, tx, Video{ID: t.VideoID, Source: sourceOf(t.VideoID)}); err != nil {
		return err
	}
	segments, err := json.Marshal(t.Segments)
	if err == nil {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO transcripts (video_id, language, source, segments) VALUES (?, ?, ?, ?)
			ON CONFLICT (video_id) DO `+onConflict,
			t.VideoID, t.Language, t.Source, string(segments))
	}
	if err != nil {
		return fmt.Errorf("save transcript of %q: %w", t.VideoID, err)
	}
	return nil
}

// CreateNote saves a note and returns its ID. The video must exist.
func (s *Store) CreateNote(ctx context.Context, n Note) (int64, error) {
	if n.CreatedAt.IsZero() {
		n.CreatedAt = time.Now()
	}
	var id int64
	err := s.write(ctx, func(tx *sql.Tx) error {
		var exists bool
		err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM videos WHERE id = ?)", n.Video.ID).Scan(&exists)
		if err != nil {
			return err
		}
		if !exists {
			return fmt.Errorf("video %q: %w", n.Video.ID, ErrNotFound)
		}
		added, err := markNoteFile(ctx, tx, n.Path)
		if err != nil {
			return err
		}
		if !added {
			// Another process may have imported the file right after it was
			// written. This note has more details, so it takes over that row.
			err := tx.QueryRowContext(ctx, `
				UPDATE notes SET model = ?, input_tokens = ?, output_tokens = ?, cost_usd = ?, created_at = ?
				WHERE id = (SELECT max(id) FROM notes
					WHERE model = '' AND path = ? AND video_id = ? AND language = ? AND detail = ? AND markdown = ?)
				RETURNING id`,
				n.Model, n.InputTokens, n.OutputTokens, n.CostUSD, n.CreatedAt.UnixMilli(),
				n.Path, n.Video.ID, n.Language, n.Detail, n.Markdown).Scan(&id)
			if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		}
		id, err = insertNote(ctx, tx, n)
		return err
	})
	if err != nil {
		return 0, fmt.Errorf("save note: %w", err)
	}
	return id, nil
}

func insertNote(ctx context.Context, tx *sql.Tx, n Note) (int64, error) {
	result, err := tx.ExecContext(ctx, `
		INSERT INTO notes (video_id, language, detail, model, markdown, path,
			input_tokens, output_tokens, cost_usd, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		n.Video.ID, n.Language, n.Detail, n.Model, n.Markdown, n.Path,
		n.InputTokens, n.OutputTokens, n.CostUSD, n.CreatedAt.UnixMilli())
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

// markNoteFile remembers that a file is in the database. It returns false if
// that was known already.
func markNoteFile(ctx context.Context, tx *sql.Tx, path string) (bool, error) {
	result, err := tx.ExecContext(ctx, "INSERT INTO note_files (name) VALUES (?) ON CONFLICT (name) DO NOTHING", noteFileName(path))
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n > 0, err
}

// noteFileName leaves out the folder, so that the notes are not imported again
// after the data folder was moved.
func noteFileName(path string) string { return strings.ToLower(filepath.Base(path)) }

// selectNotes needs the expression for the Markdown.
const selectNotes = `
	SELECT n.id, v.id, v.source, v.title, v.channel, v.duration, n.language, n.detail, coalesce(t.source, ''),
		n.model, %s, n.path, n.pinned, n.input_tokens, n.output_tokens, n.cost_usd, n.created_at
	FROM notes n JOIN videos v ON v.id = n.video_id LEFT JOIN transcripts t ON t.video_id = n.video_id `

func scanNote(row scanner) (Note, error) {
	var n Note
	var created int64
	err := row.Scan(&n.ID, &n.Video.ID, &n.Video.Source, &n.Video.Title, &n.Video.Channel, &n.Video.Duration,
		&n.Language, &n.Detail, &n.Transcript, &n.Model, &n.Markdown, &n.Path, &n.Pinned,
		&n.InputTokens, &n.OutputTokens, &n.CostUSD, &created)
	n.CreatedAt = fromMillis(created)
	return n, err
}

// Notes returns all notes without their Markdown: pinned ones first, then
// newest first.
func (s *Store) Notes(ctx context.Context) ([]Note, error) { return s.listNotes(ctx, "''") }

// FullNotes returns all notes with their Markdown in the same order.
func (s *Store) FullNotes(ctx context.Context) ([]Note, error) { return s.listNotes(ctx, "n.markdown") }

func (s *Store) listNotes(ctx context.Context, markdown string) ([]Note, error) {
	rows, err := s.db.QueryContext(ctx, fmt.Sprintf(selectNotes, markdown)+"ORDER BY n.pinned DESC, n.created_at DESC, n.id DESC")
	if err != nil {
		return nil, fmt.Errorf("list notes: %w", err)
	}
	defer rows.Close()
	var notes []Note
	for rows.Next() {
		n, err := scanNote(rows)
		if err != nil {
			return nil, fmt.Errorf("list notes: %w", err)
		}
		notes = append(notes, n)
	}
	return notes, rows.Err()
}

// Note returns one note or ErrNotFound.
func (s *Store) Note(ctx context.Context, id int64) (Note, error) {
	n, err := scanNote(s.db.QueryRowContext(ctx, fmt.Sprintf(selectNotes, "n.markdown")+"WHERE n.id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	if err != nil {
		return Note{}, fmt.Errorf("note %d: %w", id, err)
	}
	return n, nil
}

// PinNote pins or unpins a note, or returns ErrNotFound.
func (s *Store) PinNote(ctx context.Context, id int64, pinned bool) error {
	result, err := s.db.ExecContext(ctx, "UPDATE notes SET pinned = ? WHERE id = ?", pinned, id)
	if err := changedOne(result, err, ErrNotFound); err != nil {
		return fmt.Errorf("pin note %d: %w", id, err)
	}
	return nil
}

// DeleteNote removes a note or returns ErrNotFound. Its .md file stays.
func (s *Store) DeleteNote(ctx context.Context, id int64) error {
	result, err := s.db.ExecContext(ctx, "DELETE FROM notes WHERE id = ?", id)
	if err := changedOne(result, err, ErrNotFound); err != nil {
		return fmt.Errorf("delete note %d: %w", id, err)
	}
	return nil
}
