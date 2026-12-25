package transcript

import (
	"reflect"
	"testing"
)

func TestStore(t *testing.T) {
	store := Store{Dir: t.TempDir() + "/transcripts"}

	if got, err := store.Load("aaaaaaaaaaa"); got != nil || err != nil {
		t.Fatalf("empty store returned %v, %v", got, err)
	}

	lower := &Transcript{VideoID: "aaaaaaaaaaa", Language: "tr", Source: Whisper, Segments: []Segment{{0, 1.5, "ğüşiöç"}}}
	upper := &Transcript{VideoID: "aaaaaaaaaaA", Language: "en", Source: AutoCaptions}
	for _, want := range []*Transcript{lower, upper} {
		if err := store.Save(want); err != nil {
			t.Fatal(err)
		}
	}
	for _, want := range []*Transcript{lower, upper} {
		got, err := store.Load(want.VideoID)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("got %+v, %v; want %+v", got, err, want)
		}
	}
}
