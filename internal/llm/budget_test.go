package llm

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"
)

type fakeClient struct {
	response *Response
	err      error
	calls    int
}

func (f *fakeClient) Model() string { return "fake" }

func (f *fakeClient) Generate(context.Context, Request) (*Response, error) {
	f.calls++
	return f.response, f.err
}

// fakeLedger keeps calls in memory.
type fakeLedger struct {
	entries map[int64]Entry
	nextID  int64
	failed  error
}

func (f *fakeLedger) Reserve(_ context.Context, e Entry, limit float64) (int64, error) {
	if f.failed != nil {
		return 0, f.failed
	}
	total := e.CostUSD
	for _, old := range f.entries {
		total += old.CostUSD
	}
	if e.CostUSD > 0 && total > limit {
		return 0, ErrLimit
	}
	f.nextID++
	f.entries[f.nextID] = e
	return f.nextID, nil
}

func (f *fakeLedger) Settle(ctx context.Context, id int64, e Entry) error {
	f.entries[id] = e
	return ctx.Err()
}

func (f *fakeLedger) Release(ctx context.Context, id int64) error {
	delete(f.entries, id)
	return ctx.Err()
}

// newBudget charges $1 per million tokens in both directions.
func newBudget(client Client, limit float64) (*Budget, *fakeLedger) {
	ledger := &fakeLedger{entries: map[int64]Entry{}}
	return &Budget{
		Client: client, Price: Price{Input: 1, Output: 1}, LimitUSD: limit, Ledger: ledger,
		Now: func() time.Time { return time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC) },
	}, ledger
}

func TestBudgetStopsBeforeLimit(t *testing.T) {
	client := &fakeClient{response: &Response{Text: "ok", Usage: Usage{100_000, 400_000}}} // $0.50
	b, _ := newBudget(client, 1.2)
	req := Request{MaxTokens: 600_000}

	for range 2 {
		if _, entry, err := b.Generate(t.Context(), "video", req); err != nil || entry.CostUSD != 0.5 {
			t.Fatalf("%+v, %v", entry, err)
		}
	}
	if _, _, err := b.Generate(t.Context(), "video", req); !errors.Is(err, ErrLimit) {
		t.Fatalf("third call: got %v, want ErrLimit", err)
	}
	if client.calls != 2 {
		t.Errorf("client was called %d times, want 2", client.calls)
	}
}

func TestBudgetMakesNoCallItCannotRecord(t *testing.T) {
	client := &fakeClient{response: &Response{}}
	b, ledger := newBudget(client, 1)
	ledger.failed = errors.New("disk full")
	if _, _, err := b.Generate(t.Context(), "video", Request{}); err == nil || client.calls != 0 {
		t.Errorf("got %v after %d calls", err, client.calls)
	}
}

func TestBudgetRecordsCancelledCalls(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	b, ledger := newBudget(&fakeClient{response: &Response{Usage: Usage{10, 20}}, err: context.Canceled}, 1)
	if _, _, err := b.Generate(ctx, "video", Request{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
	if e := ledger.entries[1]; e.InputTokens != 10 || e.OutputTokens != 20 || e.Error != "context canceled" {
		t.Errorf("recorded %+v", e)
	}
}

func TestBudgetReleasesCallsThatWereNotBilled(t *testing.T) {
	b, ledger := newBudget(&fakeClient{err: errors.New("wrong key")}, 1)
	if _, _, err := b.Generate(t.Context(), "video", Request{}); err == nil || len(ledger.entries) != 0 {
		t.Errorf("got %v, entries %v", err, ledger.entries)
	}
}

func TestHaikuPriceDependsOnPromptLength(t *testing.T) {
	price, err := ClaudePrice("claude-haiku-5-5")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		usage Usage
		want  float64
	}{
		{Usage{100_000, 10_000}, 0.015},
		{Usage{200_000, 10_000}, 0.125},
	} {
		if got := price.Cost(tt.usage); math.Abs(got-tt.want) > 1e-9 {
			t.Errorf("Cost(%+v) = %v, want %v", tt.usage, got, tt.want)
		}
	}
	if _, err := ClaudePrice("unknown"); err == nil {
		t.Error("expected an error for an unknown model")
	}
}
