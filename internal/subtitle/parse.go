package subtitle

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/Batu-Alp/Notewise/internal/transcript"
)

type json3File struct {
	Events []struct {
		StartMs    float64 `json:"tStartMs"`
		DurationMs float64 `json:"dDurationMs"`
		Segs       []struct {
			Text string `json:"utf8"`
		} `json:"segs"`
	} `json:"events"`
}

// Parse reads YouTube's json3 subtitle format.
func Parse(data []byte) ([]transcript.Segment, error) {
	var file json3File
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("read subtitles: %w", err)
	}

	var segments []transcript.Segment
	for _, event := range file.Events {
		var text strings.Builder
		for _, seg := range event.Segs {
			text.WriteString(seg.Text)
		}
		clean := transcript.CleanText(text.String())
		if clean == "" {
			continue // styling or line-break event
		}
		segments = append(segments, transcript.Segment{
			Start: event.StartMs / 1000,
			End:   (event.StartMs + event.DurationMs) / 1000,
			Text:  clean,
		})
	}

	slices.SortStableFunc(segments, func(a, b transcript.Segment) int {
		switch {
		case a.Start < b.Start:
			return -1
		case a.Start > b.Start:
			return 1
		}
		return 0
	})
	// Auto-generated lines stay on screen while the next one is spoken.
	for i := range len(segments) - 1 {
		segments[i].End = min(segments[i].End, segments[i+1].Start)
	}
	return segments, nil
}
