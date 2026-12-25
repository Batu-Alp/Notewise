package subtitle

import (
	"testing"

	"github.com/Batu-Alp/Notewise/internal/youtube"
)

const captionURL = "https://www.youtube.com/api/timedtext?v=x&kind=asr&lang=en&fmt=json3"

func tracks(keys ...string) map[string][]youtube.Track {
	m := map[string][]youtube.Track{}
	for _, key := range keys {
		m[key] = []youtube.Track{{Ext: "vtt", URL: captionURL}, {Ext: Format, URL: captionURL}}
	}
	return m
}

func withTranslations(m map[string][]youtube.Track, keys ...string) map[string][]youtube.Track {
	for _, key := range keys {
		m[key] = []youtube.Track{{Ext: Format, URL: captionURL + "&tlang=" + key}}
	}
	return m
}

func TestChoose(t *testing.T) {
	liveChat := map[string][]youtube.Track{"live_chat": {{Ext: "json", URL: captionURL}}}
	vttOnly := map[string][]youtube.Track{"en": {{Ext: "vtt", URL: captionURL}}}

	tests := []struct {
		name     string
		language string
		manual   map[string][]youtube.Track
		auto     map[string][]youtube.Track
		want     Choice
		ok       bool
	}{
		{"human before auto", "en", tracks("en"), tracks("en-orig", "en"), Choice{Key: "en"}, true},
		{"human Turkish is trusted", "tr", tracks("tr"), tracks("tr-orig", "tr"), Choice{Key: "tr"}, true},
		{"human regional variant", "en", tracks("de", "en-GB"), nil, Choice{Key: "en-GB"}, true},
		{"human exact match before variant", "en-US", tracks("en", "en-US"), nil, Choice{Key: "en-US"}, true},
		{"human track with a name suffix", "en", tracks("en-j3PyPqV-e1s"), nil, Choice{Key: "en-j3PyPqV-e1s"}, true},
		{"auto before a human translation", "en", tracks("tr"), tracks("en-orig", "en"), Choice{Key: "en-orig", Auto: true}, true},
		{"auto when no human subtitles", "en", nil, tracks("en-orig", "en"), Choice{Key: "en-orig", Auto: true}, true},
		{"auto without original marker", "en", nil, tracks("en"), Choice{Key: "en", Auto: true}, true},
		{"auto Turkish is not trusted", "tr", nil, tracks("tr-orig", "tr"), Choice{}, false},
		{"auto Turkish variant is not trusted", "tr-TR", nil, tracks("tr"), Choice{}, false},
		{"Turkish video with translated captions", "tr", nil, withTranslations(tracks("tr"), "en"), Choice{}, false},
		{"Turkish video with human English only", "tr", tracks("en"), tracks("tr"), Choice{}, false},
		{"translated track in the video language", "en", nil, withTranslations(tracks(), "en"), Choice{}, false},
		{"live chat is not a subtitle", "en", liveChat, nil, Choice{}, false},
		{"unsupported format", "en", vttOnly, nil, Choice{}, false},
		{"nothing available", "en", nil, nil, Choice{}, false},
		{"unknown language, one human track", "", tracks("en"), nil, Choice{Key: "en"}, true},
		{"unknown language, several human tracks", "", tracks("de", "en"), nil, Choice{}, false},
		{"unknown language, original marker decides", "", tracks("de", "en"), tracks("en-orig"), Choice{Key: "en"}, true},
		{"unknown language, Turkish marker", "", nil, tracks("tr-orig", "tr"), Choice{}, false},
		{"unknown language, dubbed video", "", nil, tracks("en-orig", "tr-orig"), Choice{}, false},
		{"dubbed Turkish video", "tr", nil, tracks("en-orig", "tr-orig"), Choice{}, false},
		{"unknown language, unmarked auto only", "", nil, tracks("en"), Choice{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := Choose(&youtube.Metadata{
				Language: tt.language, Subtitles: tt.manual, AutomaticCaptions: tt.auto,
			})
			if got != tt.want || ok != tt.ok {
				t.Errorf("got %+v, %v; want %+v, %v", got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestChoiceLanguage(t *testing.T) {
	if got := (Choice{Key: "en-orig", Auto: true}).Language(); got != "en" {
		t.Errorf("got %q", got)
	}
}
