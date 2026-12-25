package youtube

import (
	"errors"
	"testing"
)

func TestParseLink(t *testing.T) {
	const id = "jNQXAC9IVRw"
	valid := map[string]string{
		"watch":              "https://www.youtube.com/watch?v=" + id,
		"no www":             "https://youtube.com/watch?v=" + id,
		"no scheme":          "youtube.com/watch?v=" + id,
		"http":               "http://www.youtube.com/watch?v=" + id,
		"mobile":             "https://m.youtube.com/watch?v=" + id,
		"music":              "https://music.youtube.com/watch?v=" + id,
		"short link":         "https://youtu.be/" + id,
		"short link share":   "https://youtu.be/" + id + "?si=abc&t=42",
		"shorts":             "https://www.youtube.com/shorts/" + id,
		"live":               "https://www.youtube.com/live/" + id + "?feature=share",
		"embed":              "https://www.youtube.com/embed/" + id,
		"nocookie embed":     "https://www.youtube-nocookie.com/embed/" + id,
		"video in playlist":  "https://www.youtube.com/watch?list=PL123&v=" + id + "&index=2",
		"start time":         "https://www.youtube.com/watch?v=" + id + "&t=1m2s",
		"upper case host":    "https://WWW.YouTube.com/watch?v=" + id,
		"trailing slash":     "https://youtu.be/" + id + "/",
		"surrounding spaces": "  https://youtu.be/" + id + "\n",
	}
	for name, link := range valid {
		t.Run(name, func(t *testing.T) {
			got, err := ParseLink(link)
			if err != nil {
				t.Fatalf("ParseLink(%q): %v", link, err)
			}
			if got != id {
				t.Errorf("ParseLink(%q) = %q, want %q", link, got, id)
			}
		})
	}

	invalid := map[string]string{
		"empty":            "",
		"plain text":       "hello",
		"bare ID":          id,
		"other site":       "https://vimeo.com/123456",
		"lookalike host":   "https://youtube.com.example.org/watch?v=" + id,
		"host in userinfo": "https://youtube.com@example.org/watch?v=" + id,
		"playlist only":    "https://www.youtube.com/playlist?list=PL123",
		"channel":          "https://www.youtube.com/@jawed",
		"home page":        "https://www.youtube.com/",
		"missing v":        "https://www.youtube.com/watch",
		"short ID":         "https://youtu.be/abc",
		"long ID":          "https://youtu.be/" + id + "x",
		"injected option":  "https://youtu.be/--exec=calc",
		"shell characters": "https://www.youtube.com/watch?v=abc%26calc.exe",
		"file scheme":      "file:///C:/video.mp4",
	}
	for name, link := range invalid {
		t.Run("invalid/"+name, func(t *testing.T) {
			got, err := ParseLink(link)
			if !errors.Is(err, ErrNotVideoLink) {
				t.Errorf("ParseLink(%q) = %q, %v; want ErrNotVideoLink", link, got, err)
			}
		})
	}
}

func TestParseLinkAcceptsIDStartingWithDash(t *testing.T) {
	got, err := ParseLink("https://youtu.be/-abcdefghi_")
	if err != nil || got != "-abcdefghi_" {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestTimestampURL(t *testing.T) {
	want := "https://www.youtube.com/watch?v=jNQXAC9IVRw&t=75s"
	if got := TimestampURL("jNQXAC9IVRw", 75); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
