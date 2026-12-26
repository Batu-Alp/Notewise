package llm

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// ErrLimit means that a call could exceed the monthly spending limit.
var ErrLimit = errors.New("monthly spending limit")

// Entry describes one call.
type Entry struct {
	Time  time.Time `json:"time"`
	Label string    `json:"label"` // what the call was for
	Model string    `json:"model"`
	Usage
	CostUSD float64 `json:"cost_usd"`
	Error   string  `json:"error,omitempty"`
}

// Budget records every call and refuses calls that could exceed the limit.
type Budget struct {
	Client   Client
	Price    Price
	LimitUSD float64 // per calendar month
	Ledger   Ledger
	Now      func() time.Time
}

// Generate reserves the highest possible cost, makes the call and records its
// real cost.
func (b *Budget) Generate(ctx context.Context, label string, req Request) (*Response, Entry, error) {
	entry := Entry{Time: b.Now(), Label: label, Model: b.Client.Model()}

	reservation := entry
	reservation.CostUSD = b.Price.Cost(Usage{InputTokens: estimateTokens(req), OutputTokens: req.MaxTokens})
	reservation.Error = "the call did not finish"
	id, err := b.Ledger.Reserve(ctx, reservation, b.LimitUSD)
	if err != nil {
		return nil, entry, err
	}

	response, callErr := b.Client.Generate(ctx, req)

	// A cancelled call has to be recorded too.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	if response == nil {
		return nil, entry, errors.Join(callErr, b.Ledger.Release(ctx, id))
	}
	entry.Usage = response.Usage
	entry.CostUSD = b.Price.Cost(response.Usage)
	if callErr != nil {
		entry.Error = callErr.Error()
	}
	if err := b.Ledger.Settle(ctx, id, entry); err != nil {
		callErr = errors.Join(callErr, fmt.Errorf("record model usage: %w", err))
	}
	return response, entry, callErr
}

// estimateTokens is deliberately high: real text has 2.5 to 4 bytes per token.
func estimateTokens(req Request) int64 {
	return int64(len(req.System)+len(req.Prompt))/2 + 100
}
