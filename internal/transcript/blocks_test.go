package transcript

import (
	"slices"
	"testing"
)

func TestBlocks(t *testing.T) {
	got := Blocks([]Segment{{0, 5, "a"}, {5, 12, "b"}, {19, 21, "c"}, {21, 30, "d"}, {60, 61, "e"}}, 20)
	want := []Segment{{0, 21, "a b c"}, {21, 30, "d"}, {60, 61, "e"}}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestClock(t *testing.T) {
	for seconds, want := range map[int]string{0: "0:00", 65: "1:05", 3599: "59:59", 3723: "1:02:03"} {
		if got := Clock(seconds); got != want {
			t.Errorf("Clock(%d) = %q, want %q", seconds, got, want)
		}
	}
}
