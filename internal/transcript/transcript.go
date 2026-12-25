// Package transcript defines the timestamped text that every source produces.
package transcript

import (
	"strings"
	"unicode"
)

// Source says where a transcript came from.
type Source string

const (
	HumanSubtitles Source = "human subtitles"
	AutoCaptions   Source = "auto captions"
	Whisper        Source = "whisper"
)

// Segment is a piece of speech. Times are in seconds.
type Segment struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Text  string  `json:"text"`
}

// Transcript is the full text of one video.
type Transcript struct {
	VideoID  string    `json:"video_id"`
	Language string    `json:"language"`
	Source   Source    `json:"source"`
	Segments []Segment `json:"segments"`
}

// minCharsPerMinute is far below normal speech (about 700 in English). Less
// than this means the subtitles cover only a small part of the video, such as
// on-screen titles.
const minCharsPerMinute = 100

// IsUsable reports whether there is enough text for a video of this length.
func IsUsable(segments []Segment, duration float64) bool {
	chars := 0
	for _, s := range segments {
		for _, r := range s.Text {
			if !unicode.IsSpace(r) {
				chars++
			}
		}
	}
	return chars > 0 && float64(chars) >= duration/60*minCharsPerMinute
}

// CleanText puts text on one line with single spaces.
func CleanText(s string) string {
	s = strings.NewReplacer("\u200b", "", "\ufeff", "").Replace(s)
	return strings.Join(strings.Fields(s), " ")
}
