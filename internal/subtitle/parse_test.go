package subtitle

import (
	"slices"
	"testing"

	"github.com/Batu-Alp/Notewise/internal/transcript"
)

func TestParse(t *testing.T) {
	data := []byte(`{"events":[
		{"tStartMs":0,"dDurationMs":9000,"id":1},
		{"tStartMs":1000,"dDurationMs":4000,"segs":[{"utf8":"hello"},{"utf8":" world","tOffsetMs":300}]},
		{"tStartMs":2990,"dDurationMs":10,"aAppend":1,"segs":[{"utf8":"\n"}]},
		{"tStartMs":3000,"dDurationMs":2500,"segs":[{"utf8":"two\nlines"}]}]}`)
	want := []transcript.Segment{
		{Start: 1, End: 3, Text: "hello world"},
		{Start: 3, End: 5.5, Text: "two lines"},
	}
	got, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestParseRejectsOtherFormats(t *testing.T) {
	if _, err := Parse([]byte("WEBVTT")); err == nil {
		t.Error("expected an error")
	}
}
