package llm

import (
	"fmt"
	"os"
	"strconv"
	"sync"
	"time"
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

	// Set by TrackMonthlySpend: spent then means month-to-date.
	month   string
	now     func() time.Time
	persist func(month time.Time, usd float64)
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
	s.rollMonthLocked()
	if s.cap > 0 && s.spent >= s.cap {
		return fmt.Errorf("%w: spent $%.4f of $%.2f", ErrSpendCap, s.spent, s.cap)
	}
	return nil
}

func (s *spendTracker) add(usd float64) {
	s.mu.Lock()
	s.rollMonthLocked()
	s.spent += usd
	persist, now := s.persist, s.now
	s.mu.Unlock()
	if persist != nil {
		persist(now(), usd)
	}
}

func (s *spendTracker) rollMonthLocked() {
	if s.now == nil {
		return
	}
	if m := monthKey(s.now()); m != s.month {
		s.month, s.spent = m, 0
	}
}

func monthKey(t time.Time) string { return t.UTC().Format("2006-01") }

// TrackMonthlySpend makes the cap a monthly one that survives restarts.
// spent is the month-to-date total from storage, and persist is called
// with every later charge. Without it the cap covers one process only,
// and a host that restarts several times a day would never reach it.
func TrackMonthlySpend(capUSD, spent float64, persist func(at time.Time, usd float64)) {
	spendGuard.mu.Lock()
	defer spendGuard.mu.Unlock()
	spendGuard.cap = capUSD
	spendGuard.spent = spent
	spendGuard.now = time.Now
	spendGuard.month = monthKey(time.Now())
	spendGuard.persist = persist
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
