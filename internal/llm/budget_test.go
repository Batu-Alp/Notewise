package llm

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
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

// newBudget charges $1 per million tokens in both directions.
func newBudget(t *testing.T, client Client, limit float64) *Budget {
	return &Budget{
		Client: client, Price: Price{Input: 1, Output: 1}, LimitUSD: limit,
		LogPath: filepath.Join(t.TempDir(), "data", "usage.jsonl"),
		Now:     func() time.Time { return time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC) },
	}
}

func TestBudgetStopsBeforeLimit(t *testing.T) {
	client := &fakeClient{response: &Response{Text: "ok", Usage: Usage{100_000, 400_000}}} // $0.50
	b := newBudget(t, client, 1.2)
	req := Request{MaxTokens: 600_000}

	if _, entry, err := b.Generate(t.Context(), "video", req); err != nil || entry.CostUSD != 0.5 {
		t.Fatalf("first call: %+v, %v", entry, err)
	}
	if _, _, err := b.Generate(t.Context(), "video", req); err != nil {
		t.Fatalf("second call: %v", err)
	}
	if _, _, err := b.Generate(t.Context(), "video", req); !errors.Is(err, ErrLimit) {
		t.Fatalf("third call: got %v, want ErrLimit", err)
	}
	if client.calls != 2 {
		t.Errorf("client was called %d times, want 2", client.calls)
	}

	b.Now = func() time.Time { return time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC) }
	if _, _, err := b.Generate(t.Context(), "video", req); err != nil {
		t.Errorf("new month: %v", err)
	}
}

func TestBudgetLogsFailedCallsThatWereBilled(t *testing.T) {
	b := newBudget(t, &fakeClient{response: &Response{Usage: Usage{10, 20}}, err: errTruncated}, 1)
	if _, _, err := b.Generate(t.Context(), "video", Request{}); !errors.Is(err, errTruncated) {
		t.Fatalf("got %v", err)
	}
	data, _ := os.ReadFile(b.LogPath)
	if !strings.Contains(string(data), `"input_tokens":10,"output_tokens":20`) {
		t.Errorf("log = %s", data)
	}
}

func TestBudgetRefusesDamagedLog(t *testing.T) {
	client := &fakeClient{response: &Response{}}
	b := newBudget(t, client, 1)
	_ = os.MkdirAll(filepath.Dir(b.LogPath), 0o755)
	if err := os.WriteFile(b.LogPath, []byte("{\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := b.Generate(t.Context(), "video", Request{}); err == nil || client.calls != 0 {
		t.Errorf("got %v after %d calls", err, client.calls)
	}
}

func TestBudgetAllowsFreeModelsWithoutLimit(t *testing.T) {
	b := newBudget(t, &fakeClient{response: &Response{Text: "ok"}}, 0)
	b.Price = Price{}
	if _, _, err := b.Generate(t.Context(), "video", Request{MaxTokens: 1000}); err != nil {
		t.Error(err)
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
