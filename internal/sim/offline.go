package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"sync"

	"github.com/veermshah/cambrian/internal/llm"
)

// OfflineBrain is a deterministic stand-in for a strategist LLM, used
// when no Anthropic key is configured. It reads the same input the real
// strategist gets and returns the same JSON shape, nudging one config
// key from simple rules. Its reasoning always starts with
// "[offline stand-in]" so a recorded run can never pass it off as
// model output. CostUSD is what the call would have cost on the
// agent's model, estimated from token counts, so selection still feels
// the price difference between Haiku, Sonnet and Opus.
type OfflineBrain struct {
	model string
	mu    sync.Mutex
	rng   *rand.Rand
}

// NewOfflineBrain returns a stand-in for model.
func NewOfflineBrain(model string, seed uint64) *OfflineBrain {
	return &OfflineBrain{model: model, rng: rand.New(rand.NewPCG(seed, 0xc0ffee))}
}

var _ llm.LLMClient = (*OfflineBrain)(nil)

type offlineInput struct {
	TaskType string                 `json:"task_type"`
	State    map[string]interface{} `json:"task_state"`
	Config   map[string]interface{} `json:"strategy_config"`
}

func (b *OfflineBrain) Complete(_ context.Context, system, user string, _ int) (*llm.LLMResponse, error) {
	var in offlineInput
	_ = json.Unmarshal([]byte(user), &in)
	b.mu.Lock()
	r := b.rng.Float64()
	b.mu.Unlock()

	reasoning, key, value, signal := b.decide(in, r)
	out := map[string]interface{}{
		"reasoning":      "[offline stand-in] " + reasoning,
		"config_changes": map[string]interface{}{},
		"action_signal":  signal,
	}
	if key != "" {
		out["config_changes"] = map[string]interface{}{key: value}
	}
	body, _ := json.Marshal(out)
	inTok := (len(system) + len(user)) / 4
	outTok := len(body)/4 + 200 // plus the thinking a real model would spend
	rate, _ := llm.RateFor(b.model)
	return &llm.LLMResponse{
		Content:      string(body),
		InputTokens:  inTok,
		OutputTokens: outTok,
		CostUSD:      float64(inTok)*rate.InputPerToken + float64(outTok)*rate.OutputPerToken,
		Model:        b.model,
	}, nil
}

func (b *OfflineBrain) CalculateCost(in, out int) float64 {
	rate, _ := llm.RateFor(b.model)
	return float64(in)*rate.InputPerToken + float64(out)*rate.OutputPerToken
}

func num(m map[string]interface{}, k string) (float64, bool) {
	v, ok := m[k]
	if !ok {
		return 0, false
	}
	f, ok := v.(float64)
	return f, ok
}

func (b *OfflineBrain) decide(in offlineInput, r float64) (reasoning, key string, value float64, signal string) {
	s, c := in.State, in.Config
	signal = "continue"
	switch in.TaskType {
	case "momentum":
		hi, _ := num(s, "window_high")
		lo, _ := num(s, "window_low")
		mid, _ := num(s, "window_mid")
		entry, ok := num(c, "entry_threshold_pct")
		if !ok || mid <= 0 {
			return "not enough price history yet; holding settings", "", 0, signal
		}
		rangePct := (hi - lo) / mid
		if rangePct > 4*entry {
			return fmt.Sprintf("lookback range %.1f%% is wide against a %.1f%% entry; raising entry to cut false breakouts", rangePct*100, entry*100),
				"entry_threshold_pct", round4(entry * (1.10 + 0.1*r)), "defensive"
		}
		return fmt.Sprintf("lookback range %.1f%% is tight; lowering entry from %.1f%% to catch smaller breakouts", rangePct*100, entry*100),
			"entry_threshold_pct", round4(entry * (0.85 + 0.1*r)), signal
	case "liquidity_provision":
		w, ok := num(c, "range_width_pct")
		if !ok {
			return "no config visible; holding", "", 0, signal
		}
		if r < 0.5 {
			return fmt.Sprintf("price drifting; widening band from %.1f%% to stay in range", w*100), "range_width_pct", round4(math.Min(w*1.15, 1)), signal
		}
		return fmt.Sprintf("fees look steady; tightening band from %.1f%% to earn more per dollar", w*100), "range_width_pct", round4(math.Max(w*0.88, 0.01)), signal
	case "liquidation_hunting":
		mp, ok := num(c, "min_profit_usd")
		if !ok {
			return "no config visible; holding", "", 0, signal
		}
		if r < 0.5 {
			return fmt.Sprintf("losing races for small loans; raising minimum profit from $%.2f", mp), "min_profit_usd", round4(mp*1.2 + 0.2), signal
		}
		return fmt.Sprintf("few candidates above the bar; lowering minimum profit from $%.2f", mp), "min_profit_usd", round4(math.Max(mp*0.8, 0.1)), signal
	case "cross_chain_yield":
		d, ok := num(c, "min_yield_diff_bps")
		if !ok {
			return "no config visible; holding", "", 0, signal
		}
		if r < 0.5 {
			return fmt.Sprintf("rebalances are paying bridge costs for thin spreads; requiring %.0f bps", d*1.25), "min_yield_diff_bps", math.Round(d * 1.25), signal
		}
		return fmt.Sprintf("leaving yield on the table; lowering the rebalance bar to %.0f bps", d*0.8), "min_yield_diff_bps", math.Round(d * 0.8), signal
	}
	return "unknown task; holding", "", 0, signal
}

func round4(f float64) float64 { return math.Round(f*1e4) / 1e4 }
