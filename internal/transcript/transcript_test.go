package transcript

import (
	"strings"
	"testing"
)

func TestIsUsable(t *testing.T) {
	speech := []Segment{{Text: strings.Repeat("word ", 150)}} // 600 letters
	tests := []struct {
		name     string
		segments []Segment
		duration float64
		want     bool
	}{
		{"normal speech", speech, 60, true},
		{"few titles in a long video", speech, 3600, false},
		{"no segments", nil, 60, false},
		{"no segments and unknown duration", nil, 0, false},
		{"unknown duration", speech, 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsUsable(tt.segments, tt.duration); got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCleanText(t *testing.T) {
	if got := CleanText("  a\n b\u200b\u00a0c "); got != "a b c" {
		t.Errorf("got %q", got)
	}
}
