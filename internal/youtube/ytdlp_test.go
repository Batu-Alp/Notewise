package youtube

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Batu-Alp/Notewise/internal/process/processtest"
)

func TestMain(m *testing.M) {
	processtest.Main(m, processtest.Programs{"yt-dlp": fakeYtDlp})
}

// fakeYtDlp knows one good video and some that fail.
func fakeYtDlp(args []string) error {
	save := func(names ...string) error {
		for _, name := range names {
			if err := os.WriteFile(filepath.Join(processtest.Value(args, "--paths"), name), []byte("x"), 0o600); err != nil {
				return err
			}
		}
		return nil
	}
	switch id := strings.TrimPrefix(args[len(args)-1], "https://www.youtube.com/watch?v="); {
	case id == "private0000":
		return errors.New("WARNING: old version\nERROR: [youtube] private0000: Private video")
	case id == "crash000000":
		return errors.New("Traceback")
	case id == "slow0000000":
		time.Sleep(time.Minute)
	case slices.Contains(args, "--dump-json"):
		fmt.Printf(`{"id":%q,"title":"Işık"}`, id)
	case slices.Contains(args, "--write-subs"):
		return save("subtitle." + processtest.Value(args, "--sub-langs") + ".json3")
	case slices.Contains(args, "--write-auto-subs"):
		return save("subtitle.a.json3", "subtitle.b.json3")
	default:
		return save("audio.webm")
	}
	return nil
}

func TestRunYtDlp(t *testing.T) {
	c := &Client{Path: processtest.Path(t, "yt-dlp")}
	if m, err := c.Metadata(t.Context(), "good0000000"); err != nil || m.Title != "Işık" {
		t.Errorf("metadata: %+v, %v", m, err)
	}
	dir := t.TempDir()
	if path, err := c.DownloadSubtitle(t.Context(), "good0000000", "tr", false, "json3", dir); err != nil || filepath.Base(path) != "subtitle.tr.json3" {
		t.Errorf("subtitle: %q, %v", path, err)
	}
	if path, err := c.DownloadAudio(t.Context(), "good0000000", dir); err != nil || path != filepath.Join(dir, "audio.webm") {
		t.Errorf("audio: %q, %v", path, err)
	}
	if _, err := c.DownloadSubtitle(t.Context(), "good0000000", "tr", true, "json3", t.TempDir()); err == nil {
		t.Error("two subtitle files were accepted")
	}
}

func TestYtDlpErrors(t *testing.T) {
	c := &Client{Path: processtest.Path(t, "yt-dlp")}
	_, err := c.DownloadAudio(t.Context(), "private0000", t.TempDir())
	if err == nil || !strings.HasSuffix(err.Error(), "yt-dlp: [youtube] private0000: Private video") {
		t.Errorf("got %v", err)
	}
	if _, err := c.Metadata(t.Context(), "crash000000"); err == nil {
		t.Error("expected an error")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	if _, err := c.Metadata(ctx, "slow0000000"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("got %v", err)
	}
}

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
