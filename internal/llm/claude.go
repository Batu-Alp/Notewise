package llm

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// Claude calls the Anthropic API.
type Claude struct {
	client anthropic.Client
	model  string
	effort string
}

// NewClaude returns a client that uses only the given key. Credentials in the
// environment are ignored.
func NewClaude(apiKey, model, effort string, opts ...option.RequestOption) *Claude {
	opts = append([]option.RequestOption{
		option.WithoutEnvironmentDefaults(), option.WithAPIKey(apiKey),
	}, opts...)
	return &Claude{client: anthropic.NewClient(opts...), model: model, effort: effort}
}

// Model returns the model ID.
func (c *Claude) Model() string { return c.model }

// Generate streams the answer, because long answers can exceed HTTP timeouts.
func (c *Claude) Generate(ctx context.Context, req Request) (*Response, error) {
	stream := c.client.Messages.NewStreaming(ctx, anthropic.MessageNewParams{
		Model:        anthropic.Model(c.model),
		MaxTokens:    req.MaxTokens,
		System:       []anthropic.TextBlockParam{{Text: req.System}},
		Messages:     []anthropic.MessageParam{anthropic.NewUserMessage(anthropic.NewTextBlock(req.Prompt))},
		OutputConfig: anthropic.OutputConfigParam{Effort: anthropic.OutputConfigEffort(c.effort)},
	})
	defer stream.Close()

	var message anthropic.Message
	started := false
	var err error
	for err == nil && stream.Next() {
		started = true
		err = message.Accumulate(stream.Current())
	}
	if err == nil {
		err = stream.Err()
	}
	if err == nil && message.StopReason == "" {
		err = errors.New("the answer ended early")
	}

	usage := Usage{
		InputTokens:  message.Usage.InputTokens + message.Usage.CacheCreationInputTokens + message.Usage.CacheReadInputTokens,
		OutputTokens: message.Usage.OutputTokens,
	}
	if err != nil {
		err = describe(err)
		if !started {
			return nil, err
		}
		// The final count never arrived, so assume the worst case.
		usage.OutputTokens = req.MaxTokens
		return &Response{Usage: usage}, err
	}

	var text strings.Builder
	for _, block := range message.Content {
		if b, ok := block.AsAny().(anthropic.TextBlock); ok {
			text.WriteString(b.Text)
		}
	}
	response := &Response{Text: text.String(), Usage: usage}

	switch message.StopReason {
	case anthropic.StopReasonEndTurn:
	case anthropic.StopReasonMaxTokens:
		return response, errTruncated
	case anthropic.StopReasonRefusal:
		return response, fmt.Errorf("the model declined the request (category %q)", message.StopDetails.Category)
	default:
		return response, fmt.Errorf("unexpected stop reason %q", message.StopReason)
	}
	if strings.TrimSpace(response.Text) == "" {
		return response, errEmpty
	}
	return response, nil
}

func describe(err error) error {
	var apiErr *anthropic.Error
	if errors.As(err, &apiErr) {
		switch apiErr.StatusCode {
		case 401:
			return errors.New("the Anthropic API rejected the key; check ANTHROPIC_API_KEY in .env")
		case 429:
			return fmt.Errorf("Anthropic rate limit reached, try again later: %w", err)
		}
	}
	return fmt.Errorf("call Claude: %w", err)
}
