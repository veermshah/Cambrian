package llm

import (
	"fmt"
	"os"
	"strconv"
	"sync"
)

// ErrSpendCap is returned by provider clients once the process has spent
// its LLM_SPEND_CAP_USD. The swarm's budget ladder (orchestrator/budget)
// throttles spend gradually over a month; this is the hard stop under
// it, sized for a fixed pool of API credit.
var ErrSpendCap = fmt.Errorf("llm: spend cap reached")

// DefaultSpendCapUSD is the hard cap when LLM_SPEND_CAP_USD is unset.
// It sits under the $100 of monthly API credit a Claude Max plan
// includes, so a misconfigured run cannot exhaust it.
const DefaultSpendCapUSD = 90.0

type spendTracker struct {
	mu    sync.Mutex
	spent float64
	cap   float64 // <= 0 means no cap
}

var spendGuard = &spendTracker{cap: capFromEnv()}

func capFromEnv() float64 {
	if v := os.Getenv("LLM_SPEND_CAP_USD"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return DefaultSpendCapUSD
}

func (s *spendTracker) check() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cap > 0 && s.spent >= s.cap {
		return fmt.Errorf("%w: spent $%.4f of $%.2f", ErrSpendCap, s.spent, s.cap)
	}
	return nil
}

func (s *spendTracker) add(usd float64) {
	s.mu.Lock()
	s.spent += usd
	s.mu.Unlock()
}

// SetSpendCap replaces the hard cap (<= 0 disables it) and resets the
// running total. Callers that manage a budget of their own, such as the
// offline simulator, call it once at start.
func SetSpendCap(usd float64) {
	spendGuard.mu.Lock()
	defer spendGuard.mu.Unlock()
	spendGuard.cap = usd
	spendGuard.spent = 0
}

// Spent returns the USD spent on real provider calls in this process.
func Spent() float64 {
	spendGuard.mu.Lock()
	defer spendGuard.mu.Unlock()
	return spendGuard.spent
}

// defaultEffort is the effort level for models that take one. Routine
// strategist decisions are bounded config tweaks, so "low" is the
// default; LLM_EFFORT raises it for the whole process.
func defaultEffort() string {
	switch v := os.Getenv("LLM_EFFORT"); v {
	case "low", "medium", "high", "xhigh", "max":
		return v
	}
	return "low"
}
