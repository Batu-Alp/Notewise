// Package llm sends prompts to a language model and keeps spending under a limit.
package llm

import (
	"context"
	"errors"
)

// Request is a single prompt.
type Request struct {
	System    string
	Prompt    string
	MaxTokens int64 // upper bound for the answer, including the model's thinking
}

// Usage counts billed tokens.
type Usage struct {
	InputTokens  int64 `json:"input_tokens"`
	OutputTokens int64 `json:"output_tokens"`
}

// Response is a complete answer.
type Response struct {
	Text  string
	Usage Usage
}

// Client is a language model.
//
// When a call fails after the provider may have started billing, Generate
// returns the error together with a response that holds the known usage.
type Client interface {
	Generate(ctx context.Context, req Request) (*Response, error)
	Model() string
}

var (
	errTruncated = errors.New("the answer was cut off at the token limit")
	errEmpty     = errors.New("the model returned no text")
)
