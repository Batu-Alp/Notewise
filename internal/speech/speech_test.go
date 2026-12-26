package speech

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Batu-Alp/Notewise/internal/process/processtest"
)

func TestMain(m *testing.M) {
	processtest.Main(m, processtest.Programs{"python": fakePiper, "ffmpeg": fakeFFmpeg})
}

func fakePiper(args []string) error {
	text, err := os.ReadFile(processtest.Value(args, "--input-file"))
	if err != nil {
		return err
	}
	if string(text) == "fail" {
		return errors.New("Traceback\nValueError: bad voice")
	}
	return os.WriteFile(processtest.Value(args, "--output-file"), text, 0o600)
}

func fakeFFmpeg(args []string) error {
	sound, err := os.ReadFile(processtest.Value(args, "-i"))
	if err != nil {
		return err
	}
	return os.WriteFile(args[len(args)-1], []byte("mp3 "+string(sound)+" "+processtest.Value(args, "-metadata")), 0o600)
}

func TestSpeakWithoutTheTools(t *testing.T) {
	s := &Speaker{Python: processtest.Path(t, "python"), FFmpeg: processtest.Path(t, "ffmpeg"),
		Voices: map[string]string{"tr": "voice.onnx"}, ListDir: t.TempDir(), TempDir: t.TempDir()}
	out := filepath.Join(t.TempDir(), "audio", "1.mp3")
	if err := s.Speak(t.Context(), "Push ışığı", "tr", "Başlık", out); err != nil {
		t.Fatal(err)
	}
	const want = "mp3 puş ışığı title=Başlık"
	if err := s.Speak(t.Context(), "fail", "tr", "", out); err == nil || !strings.HasSuffix(err.Error(), ": ValueError: bad voice") {
		t.Errorf("got %v", err)
	}
	if data, _ := os.ReadFile(out); string(data) != want {
		t.Errorf("a failure must keep the old file: got %q", data)
	}

	if err := os.Mkdir(filepath.Join(s.TempDir, "speech-1"), 0o700); err != nil {
		t.Fatal(err)
	}
	s.RemoveLeftovers()
	if left, _ := os.ReadDir(s.TempDir); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
}

func TestRespell(t *testing.T) {
	list, err := pronunciation(t.TempDir(), "tr")
	if err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string]string{
		"Push'tan sonra branch'e geç.":             "puş'tan sonra brenç'e geç.",
		"Claude Code, (cache) ve CACHE":            "Klod kod, (keş) ve keş",
		"pushlar, codebase, decode, şbug, ıqueue2": "pushlar, codebase, decode, şbug, ıqueue2",
		"load balancer build":                      "lod belensır bild",
		"GitHub'daki repo":                         "GitHub'daki repo",
		"codebase code":                            "codebase kod",
	} {
		if got, err := respell(text, list); err != nil || got != want {
			t.Errorf("respell(%q) = %q, %v, want %q", text, got, err, want)
		}
	}
	if _, err := respell("x", "# ok\nbroken line"); err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Errorf("got %v", err)
	}
}

func TestPronunciationKeepsTheUsersList(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "pronunciation.tr.txt"), []byte("a = b"), 0o600); err != nil {
		t.Fatal(err)
	}
	if list, err := pronunciation(dir, "tr"); err != nil || list != "a = b" {
		t.Errorf("got %q, %v", list, err)
	}
	if list, err := pronunciation(dir, "en"); err != nil || list != "" {
		t.Errorf("got %q, %v for a language without a list", list, err)
	}
}

func TestSpeakNeedsAVoice(t *testing.T) {
	if err := (&Speaker{}).Speak(t.Context(), "x", "tr", "", ""); !errors.Is(err, ErrNoVoice) {
		t.Errorf("got %v", err)
	}
}

// TestSpeak needs the real programs: set PIPER_PYTHON and PIPER_VOICE to run it.
func TestSpeak(t *testing.T) {
	python, voice := os.Getenv("PIPER_PYTHON"), os.Getenv("PIPER_VOICE")
	if python == "" || voice == "" {
		t.Skip("PIPER_PYTHON and PIPER_VOICE are not set")
	}
	temp := t.TempDir()
	s := &Speaker{Python: python, FFmpeg: "ffmpeg", Voices: map[string]string{"tr": voice}, ListDir: t.TempDir(), TempDir: temp}
	out := filepath.Join(t.TempDir(), "audio", "1.mp3")
	for range 2 { // the second one replaces the first
		if err := s.Speak(t.Context(), "Işık hızı.\n\nİkinci paragraf.", "tr", "Işık \"hızı\"", out); err != nil {
			t.Fatal(err)
		}
	}
	if info, err := os.Stat(out); err != nil || info.Size() < 5000 {
		t.Errorf("got %v, %v", info, err)
	}
	if left, _ := os.ReadDir(temp); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
}
