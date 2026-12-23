package llm

import "errors"

// NewAnthropicClient always fails in the browser build (cmd/sim-wasm): a
// page must never hold an API key, and leaving the SDK out keeps the
// download small.
func NewAnthropicClient(_, _ string) (LLMClient, error) {
	return nil, errors.New("llm: no model calls from the browser build")
}
