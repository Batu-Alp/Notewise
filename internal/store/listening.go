package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	sqlite3 "modernc.org/sqlite/lib"
)

// Listening is the spoken version of a note.
type Listening struct {
	NoteID       int64
	Script       string
	Model        string
	InputTokens  int64
	OutputTokens int64
	CostUSD      float64
	CreatedAt    time.Time
}

// Listening returns the script of a note, or ErrNotFound.
func (s *Store) Listening(ctx context.Context, noteID int64) (Listening, error) {
	l := Listening{NoteID: noteID}
	var created int64
	err := s.db.QueryRowContext(ctx, `
		SELECT script, model, input_tokens, output_tokens, cost_usd, created_at FROM listening WHERE note_id = ?`, noteID).
		Scan(&l.Script, &l.Model, &l.InputTokens, &l.OutputTokens, &l.CostUSD, &created)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	if err != nil {
		return Listening{}, fmt.Errorf("listening script of note %d: %w", noteID, err)
	}
	l.CreatedAt = fromMillis(created)
	return l, nil
}

// SaveListening saves or replaces the script of a note. It returns ErrNotFound
// if the note was deleted.
func (s *Store) SaveListening(ctx context.Context, l Listening) error {
	if l.CreatedAt.IsZero() {
		l.CreatedAt = time.Now()
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT OR REPLACE INTO listening (note_id, script, model, input_tokens, output_tokens, cost_usd, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		l.NoteID, l.Script, l.Model, l.InputTokens, l.OutputTokens, l.CostUSD, l.CreatedAt.UnixMilli())
	if errorCode(err) == sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY {
		err = ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("save listening script of note %d: %w", l.NoteID, err)
	}
	return nil
}
