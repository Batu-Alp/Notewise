package store

import (
	"context"
	"errors"
	"time"

	"github.com/Batu-Alp/Notewise/internal/llm"
)

var errTODO = errors.New("not implemented")

// Import copies the files that the first version of Notewise wrote into the
// database: dataDir/transcripts/*.json, dataDir/usage.jsonl and
// dataDir/notes/*.md. The files stay in place. It is called on every start, so
// it must not import anything twice, nor bring back a deleted note.
func (s *Store) Import(ctx context.Context, dataDir string) (skipped []error, err error) {
	return nil, errTODO
}

// Usage sums up the calendar month that now is in, in now's time zone.
func (s *Store) Usage(ctx context.Context, now time.Time) (UsageSummary, error) {
	return UsageSummary{}, errTODO
}

// The store is the ledger of the spending limit.
var _ llm.Ledger = (*Store)(nil)

// Reserve implements llm.Ledger.
func (s *Store) Reserve(ctx context.Context, e llm.Entry, limitUSD float64) (int64, error) {
	return 0, errTODO
}

// Settle implements llm.Ledger.
func (s *Store) Settle(ctx context.Context, id int64, e llm.Entry) error { return errTODO }

// Release implements llm.Ledger.
func (s *Store) Release(ctx context.Context, id int64) error { return errTODO }
