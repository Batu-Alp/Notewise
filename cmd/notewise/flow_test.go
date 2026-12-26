package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Batu-Alp/Notewise/internal/config"
	"github.com/Batu-Alp/Notewise/internal/process/processtest"
)

func TestMain(m *testing.M) {
	processtest.Main(m, processtest.Programs{
		"yt-dlp": fakeYtDlp, "whisper": fakeWhisper, "piper": fakePiper, "ffmpeg": fakeFFmpeg,
	})
}

func fakeYtDlp(args []string) error {
	if !slices.Contains(args, "--ignore-config") || !slices.Contains(args, "--no-cookies") {
		return errors.New("ERROR: cookies could be used")
	}
	if slices.Contains(args, "--dump-json") {
		fmt.Print(`{"id":"aaaaaaaaaaa","title":"Kuyruklar","channel":"Kanal","duration":60,"language":"tr",
			"subtitles":{"tr":[{"ext":"json3","url":"x","name":"Turkish"}]}}`)
		return nil
	}
	events := fmt.Sprintf(`{"events":[{"tStartMs":0,"dDurationMs":60000,"segs":[{"utf8":%q}]}]}`, strings.Repeat("kuyruk ", 50))
	return os.WriteFile(filepath.Join(processtest.Value(args, "--paths"), "subtitle.tr.json3"), []byte(events), 0o600)
}

func fakeWhisper([]string) error {
	fmt.Println(`{"type":"info","language":"en","duration":2}
{"type":"segment","start":0,"end":2,"text":"hello"}
{"type":"done"}`)
	return nil
}

func fakePiper(args []string) error {
	text, err := os.ReadFile(processtest.Value(args, "--input-file"))
	return errors.Join(err, os.WriteFile(processtest.Value(args, "--output-file"), text, 0o600))
}

func fakeFFmpeg(args []string) error {
	sound, err := os.ReadFile(processtest.Value(args, "-i"))
	return errors.Join(err, os.WriteFile(args[len(args)-1], sound, 0o600))
}

// fakeModel answers as Ollama.
func fakeModel(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	text := "## [0:00] Giriş\n- Kuyruk [9:59]"
	if strings.Contains(string(body), "Write the script in") {
		text = "Bir kuyruk."
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"message": map[string]string{"content": text}, "done_reason": "stop", "prompt_eval_count": 10, "eval_count": 5,
	})
}

// TestWholeFlow goes from a link and a file to notes and an MP3. Only the
// external programs and the model are fakes.
func TestWholeFlow(t *testing.T) {
	t.Chdir(t.TempDir())
	model := httptest.NewServer(http.HandlerFunc(fakeModel))
	defer model.Close()
	cfg := config.Default()
	cfg.LLM.Provider, cfg.LLM.Ollama.URL = "ollama", model.URL
	cfg.YtDlp.Path = processtest.Path(t, "yt-dlp")
	cfg.Whisper.Python = processtest.Path(t, "whisper")
	cfg.Speech = config.Speech{Python: processtest.Path(t, "piper"), FFmpeg: processtest.Path(t, "ffmpeg"), Voices: map[string]string{"tr": "v.onnx"}}
	settings, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(os.WriteFile("config.json", settings, 0o600), os.WriteFile("ders.mp4", []byte("video"), 0o600)); err != nil {
		t.Fatal(err)
	}

	// The command line.
	for _, input := range []string{"https://youtu.be/aaaaaaaaaaa", "ders.mp4"} {
		if err := start(t.Context(), []string{input, "-detail", "short"}); err != nil {
			t.Fatalf("%s: %v", input, err)
		}
	}
	for _, args := range [][]string{{"https://example.com"}, {"ders.mp4", "-lang", "x"}, {"ders.mp4", "-detail", "x"}, {"serve", "x"}} {
		if err := start(t.Context(), args); err == nil {
			t.Errorf("%q: expected an error", args)
		}
	}
	data, err := os.ReadFile(filepath.Join("data", "notes", "notes-kuyruklar.tr.short.md"))
	if text := string(data); err != nil || !strings.Contains(text, "## Giriş ([0:00](https://www.youtube.com/watch?v=aaaaaaaaaaa&t=0s))") || strings.Contains(text, "9:59](") {
		t.Errorf("note: %v\n%s", err, text)
	}

	// The server, with the same data.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	started, done := make(chan string, 1), make(chan error, 1)
	go func() { done <- serveOn(ctx, cfg, listener, func(url string) { started <- url }) }()
	url := <-started
	call := func(method, path, body string) map[string]any {
		t.Helper()
		req, _ := http.NewRequest(method, url+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		answer := map[string]any{}
		data, _ := io.ReadAll(res.Body)
		if res.Header.Get("Content-Type") == "audio/mpeg" {
			answer["audio"] = string(data)
		} else if err := json.Unmarshal(data, &answer); err != nil || res.StatusCode >= 300 {
			t.Fatalf("%s %s: %s %s", method, path, res.Status, data)
		}
		return answer
	}
	wait := func(path string) map[string]any {
		t.Helper()
		for range 500 {
			answer := call("GET", path, "")
			switch answer["status"] {
			case "done":
				return answer
			case "failed":
				t.Fatalf("%s: %v", path, answer)
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("%s did not end", path)
		return nil
	}

	job := call("POST", "/api/jobs", `{"url":"https://youtu.be/aaaaaaaaaaa","detail":"detailed"}`)
	noteID := wait(fmt.Sprintf("/api/jobs/%v", job["id"]))["note_id"]
	listening := fmt.Sprintf("/api/notes/%v/listening", noteID)
	call("POST", listening, "")
	spoken := wait(listening)
	if got := call("GET", spoken["audio_url"].(string), ""); got["audio"] != "Bir kuyruk." {
		t.Errorf("audio: %v", got)
	}
	if notes := call("GET", "/api/notes", "")["notes"].([]any); len(notes) != 3 {
		t.Errorf("%d notes, want 3", len(notes))
	}
	if usage := call("GET", "/api/usage", ""); usage["calls"] != 4.0 || usage["input_tokens"] != 40.0 {
		t.Errorf("usage: %v", usage)
	}
	cancel()
	if err := <-done; err != nil {
		t.Error(err)
	}
	if left, _ := filepath.Glob(filepath.Join("data", "tmp", "*-*")); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
}
