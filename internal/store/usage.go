package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/Batu-Alp/Notewise/internal/llm"
)

// The store is the ledger of the spending limit.
var _ llm.Ledger = (*Store)(nil)

// Usage sums up the calendar month that now is in, in now's time zone.
func (s *Store) Usage(ctx context.Context, now time.Time) (UsageSummary, error) {
	from, to := month(now)
	var u UsageSummary
	err := s.db.QueryRowContext(ctx, `
		SELECT count(*) FILTER (WHERE settled),
			coalesce(sum(input_tokens) FILTER (WHERE settled), 0),
			coalesce(sum(output_tokens) FILTER (WHERE settled), 0),
			coalesce(sum(cost_usd), 0.0)
		FROM usage WHERE time >= ? AND time < ?`, from, to).
		Scan(&u.Calls, &u.InputTokens, &u.OutputTokens, &u.CostUSD)
	if err != nil {
		return UsageSummary{}, fmt.Errorf("sum up usage: %w", err)
	}
	return u, nil
}

// month returns the start of t's calendar month and of the next one, in t's zone.
func month(t time.Time) (from, to int64) {
	first := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location())
	next := time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, t.Location())
	return first.UnixMilli(), next.UnixMilli()
}

// Reserve implements llm.Ledger.
func (s *Store) Reserve(ctx context.Context, e llm.Entry, limitUSD float64) (int64, error) {
	var id int64
	err := s.write(ctx, func(tx *sql.Tx) error {
		from, to := month(e.Time)
		var spent float64
		err := tx.QueryRowContext(ctx, "SELECT coalesce(sum(cost_usd), 0.0) FROM usage WHERE time >= ? AND time < ?", from, to).
			Scan(&spent)
		if err != nil {
			return err
		}
		if e.CostUSD > 0 && spent+e.CostUSD > limitUSD {
			return fmt.Errorf("%w: $%.4f of $%.2f is spent and this call could cost up to $%.4f",
				llm.ErrLimit, spent, limitUSD, e.CostUSD)
		}
		result, err := insertUsage(ctx, tx, e, false, nil)
		if err != nil {
			return err
		}
		id, err = result.LastInsertId()
		return err
	})
	if err != nil {
		return 0, fmt.Errorf("reserve model call: %w", err)
	}
	return id, nil
}

// insertUsage adds a row unless there is one with the same importKey, which is
// nil for calls that are not imported.
func insertUsage(ctx context.Context, tx *sql.Tx, e llm.Entry, settled bool, importKey *string) (sql.Result, error) {
	return tx.ExecContext(ctx, `
		INSERT INTO usage (time, label, model, input_tokens, output_tokens, cost_usd, error, settled, import_key)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (import_key) DO NOTHING`,
		e.Time.UnixMilli(), e.Label, e.Model, e.InputTokens, e.OutputTokens, e.CostUSD, e.Error, settled, importKey)
}

// Settle implements llm.Ledger. The time stays that of the reservation, so
// that the cost counts in the month whose limit was checked.
func (s *Store) Settle(ctx context.Context, id int64, e llm.Entry) error {
	result, err := s.db.ExecContext(ctx, `
		UPDATE usage SET label = ?, model = ?, input_tokens = ?, output_tokens = ?, cost_usd = ?, error = ?, settled = 1
		WHERE id = ? AND NOT settled`,
		e.Label, e.Model, e.InputTokens, e.OutputTokens, e.CostUSD, e.Error, id)
	if err := changedOne(result, err, ErrNotFound); err != nil {
		return fmt.Errorf("settle reservation %d: %w", id, err)
	}
	return nil
}

// Release implements llm.Ledger. A settled call was billed and cannot be released.
func (s *Store) Release(ctx context.Context, id int64) error {
	result, err := s.db.ExecContext(ctx, "DELETE FROM usage WHERE id = ? AND NOT settled", id)
	if err := changedOne(result, err, ErrNotFound); err != nil {
		return fmt.Errorf("release reservation %d: %w", id, err)
	}
	return nil
}
