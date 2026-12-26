package store

import (
	"context"
	"errors"
	"math"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/Batu-Alp/Notewise/internal/llm"
)

var istanbul = time.FixedZone("TRT", 3*3600)

func entry(at time.Time, cost float64) llm.Entry {
	return llm.Entry{Time: at, Label: "video", Model: "m", CostUSD: cost}
}

func TestLedger(t *testing.T) {
	s := openTest(t)
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, istanbul)
	wantUsage := func(want UsageSummary) {
		t.Helper()
		if got, err := s.Usage(t.Context(), now); err != nil || got != want {
			t.Errorf("got %+v, %v, want %+v", got, err, want)
		}
	}
	wantUsage(UsageSummary{})

	id, err := s.Reserve(t.Context(), entry(now, 0.75), 1)
	must(t, err)
	wantUsage(UsageSummary{CostUSD: 0.75})

	_, err = s.Reserve(t.Context(), entry(now, 0.5), 1)
	wantErr(t, err, llm.ErrLimit)
	for _, amount := range []string{"$0.7500", "$1.00", "$0.5000"} {
		if !strings.Contains(err.Error(), amount) {
			t.Errorf("%q does not state %s", err, amount)
		}
	}

	// The entry's time does not move the cost to another month.
	real := entry(time.Time{}, 0.25)
	real.Usage = llm.Usage{InputTokens: 100, OutputTokens: 50}
	must(t, s.Settle(t.Context(), id, real))
	settled := UsageSummary{Calls: 1, InputTokens: 100, OutputTokens: 50, CostUSD: 0.25}
	wantUsage(settled)

	// A settled call was billed.
	wantErr(t, s.Release(t.Context(), id), ErrNotFound)
	wantErr(t, s.Settle(t.Context(), id, real), ErrNotFound)
	wantUsage(settled)

	id, err = s.Reserve(t.Context(), entry(now, 0.75), 1) // exactly the limit
	must(t, err)
	free, err := s.Reserve(t.Context(), entry(now, 0), 0)
	must(t, err)
	must(t, s.Release(t.Context(), free))
	must(t, s.Release(t.Context(), id))
	wantUsage(settled)
	wantErr(t, s.Release(t.Context(), id), ErrNotFound)
	wantErr(t, s.Settle(t.Context(), id, real), ErrNotFound)

	for _, cost := range []float64{-1, math.NaN()} {
		if _, err := s.Reserve(t.Context(), entry(now, cost), 1); err == nil {
			t.Errorf("reserved a cost of %v", cost)
		}
	}
}

func TestMonthInLocalTime(t *testing.T) {
	s := openTest(t)
	december := time.Date(2026, 12, 1, 0, 0, 0, 0, istanbul) // 30 November, 21:00 UTC
	january := time.Date(2027, 1, 1, 0, 0, 0, 0, istanbul)
	for _, e := range []llm.Entry{
		entry(december.Add(-time.Millisecond).UTC(), 1),
		entry(december.UTC(), 2),
		entry(january.Add(-time.Millisecond).UTC(), 4),
		entry(january.UTC(), 8),
	} {
		_, err := s.Reserve(t.Context(), e, 100)
		must(t, err)
	}
	for _, test := range []struct {
		now  time.Time
		want float64
	}{
		{december.Add(-time.Hour), 1},
		{december, 6},
		{january.Add(-time.Nanosecond), 6},
		{january, 8},
		{december.UTC(), 3}, // November in UTC
		{january.UTC(), 12}, // December in UTC
	} {
		if u, err := s.Usage(t.Context(), test.now); err != nil || u.CostUSD != test.want {
			t.Errorf("%v: got %v, %v, want %v", test.now, u.CostUSD, err, test.want)
		}
	}

	// Reserve counts the same month: 6 is spent in December.
	_, err := s.Reserve(t.Context(), entry(december, 1), 6.5)
	wantErr(t, err, llm.ErrLimit)
	_, err = s.Reserve(t.Context(), entry(december, 1), 7)
	must(t, err)
}

func TestReserveConcurrently(t *testing.T) {
	path := testPath(t)
	stores := []*Store{openAt(t, path), openAt(t, path)}
	now := time.Now()
	parallel(40, func(i int) {
		_, err := stores[i%2].Reserve(context.Background(), entry(now, 0.25), 3)
		if err != nil && !errors.Is(err, llm.ErrLimit) {
			t.Error(err)
		}
	})
	if u, err := stores[0].Usage(t.Context(), now); err != nil || u.CostUSD != 3 {
		t.Errorf("reserved %v, %v, want exactly the limit of 3", u.CostUSD, err)
	}
}

// TestSecondProcess starts this test program several times on one new file.
func TestSecondProcess(t *testing.T) {
	const env = "NOTEWISE_TEST_DATABASE"
	if path := os.Getenv(env); path != "" {
		s := openAt(t, path)
		for range 10 {
			_, err := s.Reserve(t.Context(), llm.Entry{Time: time.Now(), CostUSD: 0.25}, 5)
			if err != nil && !errors.Is(err, llm.ErrLimit) {
				t.Fatal(err)
			}
		}
		return
	}

	path := testPath(t)
	parallel(4, func(int) { // 40 calls, of which 20 fit
		cmd := exec.Command(os.Args[0], "-test.run=^TestSecondProcess$")
		cmd.Env = append(os.Environ(), env+"="+path)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("%v\n%s", err, out)
		}
	})
	u, err := openAt(t, path).Usage(t.Context(), time.Now())
	if err != nil || u.CostUSD != 5 {
		t.Errorf("got %+v, %v, want exactly the limit of 5", u, err)
	}
}
