package llm

import "context"

// Ledger records model calls and enforces the monthly limit across processes.
//
// The highest possible cost is recorded before a call, so a call that cannot be
// logged is never made and a crash cannot hide spending.
type Ledger interface {
	// Reserve records a call that is about to start. e.CostUSD is the most it
	// can cost. In one transaction it adds up the calendar month of e.Time, in
	// that time's zone, and returns an error wrapping ErrLimit, which states
	// the amounts, if the call could exceed limitUSD. Free calls always pass.
	Reserve(ctx context.Context, e Entry, limitUSD float64) (id int64, err error)
	// Settle replaces the reservation with the real usage and cost.
	Settle(ctx context.Context, id int64, e Entry) error
	// Release removes the reservation of a call that was never billed.
	Release(ctx context.Context, id int64) error
}
