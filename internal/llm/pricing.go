package llm

import "fmt"

// Price is in US dollars per million tokens.
type Price struct {
	Input, Output float64
	// Some models cost more when the prompt is longer than LongPrompt tokens.
	LongPrompt            int64
	LongInput, LongOutput float64
}

// Prices from https://platform.claude.com/docs/en/about-claude/pricing,
// checked on 2026-12-25.
var claudePrices = map[string]Price{
	"claude-haiku-5-5":  {Input: 0.10, Output: 0.50, LongPrompt: 100_000, LongInput: 0.50, LongOutput: 2.50},
	"claude-sonnet-5-6": {Input: 2, Output: 10},
}

// ClaudePrice returns the price of a Claude model. Unknown models are an error
// because the spending limit could not be enforced for them.
func ClaudePrice(model string) (Price, error) {
	price, ok := claudePrices[model]
	if !ok {
		return Price{}, fmt.Errorf("no price is known for model %q; add it to internal/llm/pricing.go", model)
	}
	return price, nil
}

// Cost returns the price of a call in US dollars.
func (p Price) Cost(u Usage) float64 {
	input, output := p.Input, p.Output
	if p.LongPrompt > 0 && u.InputTokens > p.LongPrompt {
		input, output = p.LongInput, p.LongOutput
	}
	return (float64(u.InputTokens)*input + float64(u.OutputTokens)*output) / 1e6
}
