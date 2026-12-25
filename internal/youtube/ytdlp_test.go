package youtube

import (
	"slices"
	"testing"
)

func TestArgsKeepURLLastAndSeparate(t *testing.T) {
	c := &Client{Path: "yt-dlp", JSRuntime: "node"}
	args := c.args("-abcdefghi_", "--dump-json")

	want := []string{"--", "https://www.youtube.com/watch?v=-abcdefghi_"}
	if got := args[len(args)-2:]; !slices.Equal(got, want) {
		t.Errorf("last arguments = %q, want %q", got, want)
	}
	for _, flag := range []string{"--ignore-config", "--no-cookies", "--no-cookies-from-browser", "--no-playlist"} {
		if !slices.Contains(args, flag) {
			t.Errorf("missing %s", flag)
		}
	}
}

func TestParseMetadata(t *testing.T) {
	data := []byte(`{"id":"jNQXAC9IVRw","title":"Me at the zoo","duration":19,"language":null,
		"live_status":"not_live","chapters":null,
		"subtitles":{"en":[{"ext":"json3","url":"https://example.com","name":"English"}]}}`)
	m, err := parseMetadata(data, "jNQXAC9IVRw")
	if err != nil {
		t.Fatal(err)
	}
	if m.Title != "Me at the zoo" || m.Language != "" || len(m.Subtitles["en"]) != 1 {
		t.Errorf("unexpected metadata: %+v", m)
	}
}

func TestParseMetadataRejects(t *testing.T) {
	for name, data := range map[string]string{
		"other video": `{"id":"aaaaaaaaaaa"}`,
		"live":        `{"id":"jNQXAC9IVRw","live_status":"is_live"}`,
		"not JSON":    `oops`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := parseMetadata([]byte(data), "jNQXAC9IVRw"); err == nil {
				t.Error("expected an error")
			}
		})
	}
}

func TestErrorLines(t *testing.T) {
	stderr := "WARNING: something\nERROR: [youtube] abc: Video unavailable\n"
	if got := errorLines(stderr); got != "[youtube] abc: Video unavailable" {
		t.Errorf("got %q", got)
	}
}
