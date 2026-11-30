package llm

import (
	"context"
	"fmt"
)

// Unavailable returns a client whose calls fail with reason. The runtime
// uses it when an agent's model has no API key yet, so the agent still
// boots and trades on its deterministic fast loop; only its strategist
// cycles fail, and they log and carry on.
func Unavailable(model string, reason error) LLMClient {
	return unavailable{model: model, reason: reason}
}

type unavailable struct {
	model  string
	reason error
}

func (u unavailable) Complete(context.Context, string, string, int) (*LLMResponse, error) {
	return nil, fmt.Errorf("llm: %s unavailable: %w", u.model, u.reason)
}

func (u unavailable) CalculateCost(in, out int) float64 { return computeCost(u.model, in, out) }
