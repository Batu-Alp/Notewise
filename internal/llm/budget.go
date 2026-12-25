package llm

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// ErrLimit means that a call could exceed the monthly spending limit.
var ErrLimit = errors.New("monthly spending limit")

// Entry is one line of the usage log.
type Entry struct {
	Time  time.Time `json:"time"`
	Label string    `json:"label"` // what the call was for
	Model string    `json:"model"`
	Usage
	CostUSD float64 `json:"cost_usd"`
	Error   string  `json:"error,omitempty"`
}

// Budget logs every call and refuses calls that could exceed the limit.
type Budget struct {
	Client   Client
	Price    Price
	LimitUSD float64 // per calendar month
	LogPath  string  // JSON lines
	Now      func() time.Time
}

// Generate checks the limit, makes the call and logs its cost.
func (b *Budget) Generate(ctx context.Context, label string, req Request) (*Response, Entry, error) {
	entry := Entry{Time: b.Now(), Label: label, Model: b.Client.Model()}

	if err := os.MkdirAll(filepath.Dir(b.LogPath), 0o755); err != nil {
		return nil, entry, err
	}
	// Open the log first, so that no call is made that cannot be logged.
	log, err := os.OpenFile(b.LogPath, os.O_RDWR|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return nil, entry, fmt.Errorf("open usage log: %w", err)
	}
	defer log.Close()

	spent, err := monthlyCost(log, entry.Time)
	if err != nil {
		return nil, entry, err
	}
	worst := b.Price.Cost(Usage{InputTokens: estimateTokens(req), OutputTokens: req.MaxTokens})
	if worst > 0 && spent+worst > b.LimitUSD {
		return nil, entry, fmt.Errorf("%w: $%.4f of $%.2f is spent and this call could cost up to $%.4f",
			ErrLimit, spent, b.LimitUSD, worst)
	}

	response, callErr := b.Client.Generate(ctx, req)
	if response == nil {
		return nil, entry, callErr
	}
	entry.Usage = response.Usage
	entry.CostUSD = b.Price.Cost(response.Usage)
	if callErr != nil {
		entry.Error = callErr.Error()
	}
	line, err := json.Marshal(entry)
	if err == nil {
		_, err = log.Write(append(line, '\n'))
	}
	if err != nil {
		err = fmt.Errorf("write usage log: %w", err)
	}
	return response, entry, errors.Join(callErr, err)
}

// monthlyCost adds up the entries in the calendar month of now. A damaged line
// is an error, because skipping it would undercount.
func monthlyCost(log *os.File, now time.Time) (float64, error) {
	total := 0.0
	lines := bufio.NewScanner(log)
	lines.Buffer(nil, 1<<20)
	for n := 1; lines.Scan(); n++ {
		var e Entry
		if err := json.Unmarshal(lines.Bytes(), &e); err != nil {
			return 0, fmt.Errorf("usage log %s, line %d: %w", log.Name(), n, err)
		}
		t := e.Time.In(now.Location())
		if t.Year() == now.Year() && t.Month() == now.Month() {
			total += e.CostUSD
		}
	}
	return total, lines.Err()
}

// estimateTokens is deliberately high: real text has 2.5 to 4 bytes per token.
func estimateTokens(req Request) int64 {
	return int64(len(req.System)+len(req.Prompt))/2 + 100
}
