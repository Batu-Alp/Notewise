package llm

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOllamaGenerate(t *testing.T) {
	reply := `{"message":{"content":"notes"},"done_reason":"stop","prompt_eval_count":10,"eval_count":5}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.URL.Path != "/api/chat" || !strings.Contains(string(body), `"num_ctx":8000`) {
			t.Errorf("unexpected request %s: %s", r.URL.Path, body)
		}
		_, _ = io.WriteString(w, reply)
	}))
	defer server.Close()
	client := &Ollama{BaseURL: server.URL + "/", ModelName: "m", ContextTokens: 8000}

	got, err := client.Generate(t.Context(), Request{Prompt: "p", MaxTokens: 100})
	if err != nil || got.Text != "notes" || got.Usage != (Usage{10, 5}) {
		t.Errorf("got %+v, %v", got, err)
	}

	reply = `{"message":{"content":"half"},"done_reason":"length"}`
	if _, err := client.Generate(t.Context(), Request{Prompt: "p", MaxTokens: 100}); !errors.Is(err, errTruncated) {
		t.Errorf("got %v, want errTruncated", err)
	}
}

func TestOllamaRejectsPromptThatWouldBeCut(t *testing.T) {
	client := &Ollama{BaseURL: "http://127.0.0.1:1", ModelName: "m", ContextTokens: 1000}
	_, err := client.Generate(t.Context(), Request{Prompt: strings.Repeat("a", 4000), MaxTokens: 100})
	if err == nil || !strings.Contains(err.Error(), "context_tokens") {
		t.Errorf("got %v", err)
	}
}
