package llm

// Per-model token rates. Anthropic and OpenAI quote per
// million tokens; we store dollars-per-token directly so CalculateCost
// is a single multiplication. Rates are the public list price — discounts
// (Anthropic prompt caching, OpenAI batch tier) land in the rates field
// when the orchestrator opts in.
//
// Update procedure: when the user notes a rate change in the PR
// description, bump the values here and the rates_test.go expectations.
// Never look up rates at runtime — the strategist's fitness signal
// depends on them being deterministic across runs.
//
// Source links (current as of snapshot date):
//   Anthropic: https://www.anthropic.com/pricing
//   OpenAI:    https://openai.com/api/pricing/

// RatesSnapshotDate is the YYYY-MM-DD this table was verified.
const RatesSnapshotDate = "2026-11-28"

// ModelRate is dollars per single token (so the constants below look
// small — multiply per-million by 1e-6 mentally when comparing to docs).
//
// CacheReadMultiplier is the price of a cached input token relative to
// InputPerToken. Cache writes (5-minute TTL) cost 1.25x input on every
// Anthropic model. Zero means the provider has no prompt caching we use.
type ModelRate struct {
	InputPerToken       float64
	OutputPerToken      float64
	CacheReadMultiplier float64
}

// cacheWriteMultiplier is the 5-minute prompt-cache write premium.
const cacheWriteMultiplier = 1.25

// modelRates is the canonical rate table. Keys are the model IDs callers
// pass to llm.Get().
var modelRates = map[string]ModelRate{
	// Anthropic, current generation (Nov 2026) — input / output per 1M:
	//   opus-5-5:   $4.00 / $20.00, cache reads $0.20 (0.05x)
	//   sonnet-5-5: $2.00 / $10.00, cache reads $0.10 (0.05x)
	//   haiku-5-5:  $0.10 / $0.50 for prompts up to 100K tokens; cache
	//               reads priced at the standard 0.1x
	"claude-opus-5-5":   {InputPerToken: 4.00 / 1_000_000, OutputPerToken: 20.00 / 1_000_000, CacheReadMultiplier: 0.05},
	"claude-sonnet-5-5": {InputPerToken: 2.00 / 1_000_000, OutputPerToken: 10.00 / 1_000_000, CacheReadMultiplier: 0.05},
	"claude-haiku-5-5":  {InputPerToken: 0.10 / 1_000_000, OutputPerToken: 0.50 / 1_000_000, CacheReadMultiplier: 0.1},

	// Anthropic, previous generation. Kept so genomes seeded before the
	// 5.5 upgrade still resolve and their fitness history stays priced.
	//   haiku-4-5:  $1.00 / $5.00
	//   sonnet-4-6: $3.00 / $15.00
	//   opus-4-7:   $5.00 / $25.00
	"claude-haiku-4-5-20251001": {InputPerToken: 1.00 / 1_000_000, OutputPerToken: 5.00 / 1_000_000, CacheReadMultiplier: 0.1},
	"claude-sonnet-4-6":         {InputPerToken: 3.00 / 1_000_000, OutputPerToken: 15.00 / 1_000_000, CacheReadMultiplier: 0.1},
	"claude-opus-4-7":           {InputPerToken: 5.00 / 1_000_000, OutputPerToken: 25.00 / 1_000_000, CacheReadMultiplier: 0.1},

	// OpenAI — input / output per 1M tokens (USD). Fallback provider.
	//   gpt-4o:      $2.50 / $10.00
	//   gpt-4o-mini: $0.15 / $0.60
	"gpt-4o":      {InputPerToken: 2.50 / 1_000_000, OutputPerToken: 10.00 / 1_000_000},
	"gpt-4o-mini": {InputPerToken: 0.15 / 1_000_000, OutputPerToken: 0.60 / 1_000_000},
}

// Usage is the token breakdown of one call. InputTokens excludes cached
// tokens, matching the Anthropic usage block.
type Usage struct {
	InputTokens      int
	OutputTokens     int
	CacheWriteTokens int
	CacheReadTokens  int
}

// computeUsageCost prices a call including prompt-cache reads and writes.
func computeUsageCost(model string, u Usage) float64 {
	r, ok := modelRates[model]
	if !ok {
		return 0
	}
	in := float64(u.InputTokens) +
		float64(u.CacheWriteTokens)*cacheWriteMultiplier +
		float64(u.CacheReadTokens)*r.CacheReadMultiplier
	return in*r.InputPerToken + float64(u.OutputTokens)*r.OutputPerToken
}

// RateFor returns the rate row for the given model, or zero values when
// the model is unknown. Callers should validate the model name via the
// registry before calling.
func RateFor(model string) (ModelRate, bool) {
	r, ok := modelRates[model]
	return r, ok
}

// computeCost is the shared implementation used by every provider's
// CalculateCost. Lives here (not in each provider file) so that a
// rate-table edit is the only place a price change touches.
func computeCost(model string, inputTokens, outputTokens int) float64 {
	r, ok := modelRates[model]
	if !ok {
		return 0
	}
	return float64(inputTokens)*r.InputPerToken + float64(outputTokens)*r.OutputPerToken
}
