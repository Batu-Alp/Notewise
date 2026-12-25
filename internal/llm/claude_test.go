package llm

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

const messageStart = `{"type":"message_start","message":{"id":"m","type":"message","role":"assistant","model":"claude-haiku-5-5","content":[],"stop_reason":null,"usage":{"input_tokens":1000,"output_tokens":1}}}`

func answer(text, stopReason string) []string {
	return []string{
		messageStart,
		`{"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":"","signature":""}}`,
		`{"type":"content_block_stop","index":0}`,
		`{"type":"content_block_start","index":1,"content_block":{"type":"text","text":""}}`,
		fmt.Sprintf(`{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":%q}}`, text),
		`{"type":"content_block_stop","index":1}`,
		fmt.Sprintf(`{"type":"message_delta","delta":{"stop_reason":%q},"usage":{"output_tokens":200}}`, stopReason),
		`{"type":"message_stop"}`,
	}
}

func claudeWith(t *testing.T, events []string) (*Claude, *string) {
	t.Helper()
	var body string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		body = string(data)
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Error("missing API key header")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for _, event := range events {
			name := strings.Split(event, `"`)[3]
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, event)
		}
	}))
	t.Cleanup(server.Close)
	return NewClaude("test-key", "claude-haiku-5-5", "medium", option.WithBaseURL(server.URL), option.WithMaxRetries(0)), &body
}

func TestClaudeGenerate(t *testing.T) {
	client, body := claudeWith(t, answer("notes", "end_turn"))
	got, err := client.Generate(t.Context(), Request{System: "s", Prompt: "p", MaxTokens: 5000})
	if err != nil {
		t.Fatal(err)
	}
	if got.Text != "notes" || got.Usage != (Usage{InputTokens: 1000, OutputTokens: 200}) {
		t.Errorf("got %+v", got)
	}
	for _, want := range []string{`"effort":"medium"`, `"max_tokens":5000`, `"model":"claude-haiku-5-5"`} {
		if !strings.Contains(*body, want) {
			t.Errorf("request does not contain %s: %s", want, *body)
		}
	}
}

func TestClaudeReportsUsageWhenAnswerIsNotUsable(t *testing.T) {
	tests := []struct {
		name   string
		events []string
		output int64
	}{
		{"cut off", answer("half", "max_tokens"), 200},
		{"refused", answer("", "refusal"), 200},
		{"empty", answer(" ", "end_turn"), 200},
		{"connection lost", answer("half", "end_turn")[:5], 5000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, _ := claudeWith(t, tt.events)
			got, err := client.Generate(t.Context(), Request{MaxTokens: 5000})
			if err == nil {
				t.Fatal("expected an error")
			}
			if got == nil || got.Usage != (Usage{InputTokens: 1000, OutputTokens: tt.output}) {
				t.Errorf("got %+v", got)
			}
		})
	}
}

func TestClaudeRejectedKeyIsNotBilled(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()
	client := NewClaude("bad", "claude-haiku-5-5", "medium", option.WithBaseURL(server.URL), option.WithMaxRetries(0))
	got, err := client.Generate(t.Context(), Request{MaxTokens: 10})
	if got != nil || err == nil || errors.Is(err, errEmpty) || !strings.Contains(err.Error(), ".env") {
		t.Errorf("got %+v, %v", got, err)
	}
}
