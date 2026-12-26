package whisper

import (
	"slices"
	"strings"
	"testing"

	"github.com/Batu-Alp/Notewise/internal/transcript"
)

func TestRead(t *testing.T) {
	output := `{"type":"info","language":"tr","duration":10}
{"type":"segment","start":0,"end":5,"text":" \u015fimdi ba\u015flayal\u0131m"}
{"type":"segment","start":5,"end":10.4,"text":" "}
{"type":"done"}
`
	var progress []float64
	got, err := read(strings.NewReader(output), func(p float64) { progress = append(progress, p) })
	if err != nil {
		t.Fatal(err)
	}
	want := []transcript.Segment{{Start: 0, End: 5, Text: "şimdi başlayalım"}}
	if got.Language != "tr" || !slices.Equal(got.Segments, want) {
		t.Errorf("got %+v", got)
	}
	if !slices.Equal(progress, []float64{0, 0.5, 1}) {
		t.Errorf("progress = %v", progress)
	}
}

func TestReadRejectsIncompleteOutput(t *testing.T) {
	for name, output := range map[string]string{
		"stopped early": `{"type":"info","language":"en","duration":10}`,
		"not JSON":      "Traceback",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := read(strings.NewReader(output), func(float64) {}); err == nil {
				t.Error("expected an error")
			}
		})
	}
}
