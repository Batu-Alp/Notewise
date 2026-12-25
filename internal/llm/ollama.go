package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// Ollama calls a model that runs on this computer.
type Ollama struct {
	BaseURL       string
	ModelName     string
	ContextTokens int64 // Ollama silently drops the start of longer prompts
}

// Model returns the model name.
func (o *Ollama) Model() string { return o.ModelName }

// Generate sends the prompt and waits for the complete answer.
func (o *Ollama) Generate(ctx context.Context, req Request) (*Response, error) {
	if needed := estimateTokens(req); needed >= o.ContextTokens {
		return nil, fmt.Errorf("the transcript may need %d tokens but ollama.context_tokens is %d", needed, o.ContextTokens)
	}
	body, err := json.Marshal(map[string]any{
		"model":  o.ModelName,
		"stream": false,
		"messages": []map[string]string{
			{"role": "system", "content": req.System},
			{"role": "user", "content": req.Prompt},
		},
		"options": map[string]any{"num_ctx": o.ContextTokens, "num_predict": req.MaxTokens},
	})
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(o.BaseURL, "/")+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("call Ollama: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		message, _ := io.ReadAll(io.LimitReader(res.Body, 500))
		return nil, fmt.Errorf("call Ollama: %s: %s", res.Status, bytes.TrimSpace(message))
	}

	var answer struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		DoneReason      string `json:"done_reason"`
		PromptEvalCount int64  `json:"prompt_eval_count"`
		EvalCount       int64  `json:"eval_count"`
	}
	if err := json.NewDecoder(res.Body).Decode(&answer); err != nil {
		return nil, fmt.Errorf("read Ollama answer: %w", err)
	}
	response := &Response{
		Text:  answer.Message.Content,
		Usage: Usage{InputTokens: answer.PromptEvalCount, OutputTokens: answer.EvalCount},
	}
	if answer.DoneReason == "length" {
		return response, errTruncated
	}
	if strings.TrimSpace(response.Text) == "" {
		return response, errEmpty
	}
	return response, nil
}
