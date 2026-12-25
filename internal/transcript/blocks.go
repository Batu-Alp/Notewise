package transcript

import (
	"fmt"
	"strings"
)

// Blocks joins neighboring segments into pieces of about the given number of
// seconds. Fewer timestamps make the prompt shorter.
func Blocks(segments []Segment, seconds float64) []Segment {
	var blocks []Segment
	for _, s := range segments {
		if n := len(blocks); n > 0 && s.Start < blocks[n-1].Start+seconds {
			last := &blocks[n-1]
			last.Text += " " + s.Text
			last.End = max(last.End, s.End)
			continue
		}
		blocks = append(blocks, s)
	}
	return blocks
}

// Clock formats seconds as m:ss or h:mm:ss.
func Clock(seconds int) string {
	h, m, s := seconds/3600, seconds/60%60, seconds%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

// Words counts the words in all segments.
func Words(segments []Segment) int {
	n := 0
	for _, s := range segments {
		n += len(strings.Fields(s.Text))
	}
	return n
}
