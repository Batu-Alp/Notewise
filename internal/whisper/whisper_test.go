package whisper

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
	"github.com/Batu-Alp/Notewise/internal/transcript"
)

func TestMain(m *testing.M) {
	processtest.Main(m, processtest.Programs{"python": fakePython})
}

// fakePython answers as scripts/transcribe.py. The name of the media file says
// what happens.
func fakePython(args []string) error {
	script := args[slices.Index(args, "utf8")+1]
	if _, err := os.Stat(script); err != nil {
		return err
	}
	const info = `{"type":"info","language":"tr","duration":10}` + "\n"
	switch args[len(args)-1] {
	case "good":
		fmt.Printf(info+`{"type":"segment","start":0,"end":5,"text":"%s %s"}`+"\n"+`{"type":"done"}`+"\n",
			processtest.Value(args, "--language"), os.Getenv("HF_HOME"))
	case "short":
		fmt.Print(info)
	case "slow":
		fmt.Print(info)
		time.Sleep(time.Minute)
	case "garbage":
		fmt.Println("oops")
		return errors.New("Traceback:\n  line 1\nRuntimeError: CUDA out of memory")
	default:
		return errors.New("Traceback:\n  line 1\nRuntimeError: CUDA out of memory\n")
	}
	return nil
}

func TestTranscribe(t *testing.T) {
	r := &Runner{Python: processtest.Path(t, "python"), CacheDir: "cache"}
	dir := t.TempDir()
	got, err := r.Transcribe(t.Context(), "good", dir, "tr", func(float64) {})
	if err != nil || len(got.Segments) != 1 || got.Segments[0].Text != "tr cache" {
		t.Errorf("got %+v, %v", got, err)
	}
	for media, want := range map[string]string{
		"broken":  "whisper: RuntimeError: CUDA out of memory",
		"garbage": "whisper: RuntimeError: CUDA out of memory", // the cause, not the bad output
		"short":   "whisper stopped before the end of the audio",
	} {
		if _, err := r.Transcribe(t.Context(), media, dir, "", func(float64) {}); err == nil || err.Error() != want {
			t.Errorf("%s: got %v", media, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	if _, err := r.Transcribe(ctx, "slow", dir, "", func(float64) { cancel() }); !errors.Is(err, context.Canceled) {
		t.Errorf("cancel: got %v", err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*")); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
	r.Python = filepath.Join(dir, "none")
	if _, err := r.Transcribe(t.Context(), "good", dir, "", func(float64) {}); err == nil {
		t.Error("expected an error for a missing program")
	}
}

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
