// Package sim runs Cambrian's evolutionary loop offline, against a
// simulated market, and records everything for the showcase site.
//
// It reuses the production code paths wherever they exist: the four
// task implementations trade through a chain.ChainClient, strategists
// are agent.Strategist on a real llm.LLMClient, lifecycle decisions come
// from orchestrator.DeterministicLifecyclePolicy, parents are drawn by
// orchestrator.ProposeOffspring (MAP-Elites archive with clade Thompson
// sampling), and offspring go through orchestrator.QualityCheck,
// AdversarialReview and GeneratePostmortem when an LLM is configured.
// What the package adds is the market, the clock, the ledger, and the
// recorder.
package sim

import (
	"math"
	"math/rand/v2"
	"time"
)

// Regime is a market state with its own drift and volatility.
type Regime string

const (
	RegimeBull     Regime = "bull"
	RegimeBear     Regime = "bear"
	RegimeChop     Regime = "chop"
	RegimeCrash    Regime = "crash"
	RegimeRecovery Regime = "recovery"
)

// regimeParams are daily log-return drift and volatility for SOL; ETH
// moves with correlation 0.8 at 0.75x SOL's volatility. Yield and
// borrowing demand also key off the regime.
type regimeParams struct {
	driftPerDay float64
	volPerDay   float64
	minDays     int
	maxDays     int
	yieldBias   float64 // added to base lending APY
}

var regimes = map[Regime]regimeParams{
	RegimeBull:     {driftPerDay: 0.012, volPerDay: 0.035, minDays: 3, maxDays: 8, yieldBias: 0.05},
	RegimeBear:     {driftPerDay: -0.010, volPerDay: 0.040, minDays: 3, maxDays: 7, yieldBias: -0.02},
	RegimeChop:     {driftPerDay: 0.000, volPerDay: 0.025, minDays: 2, maxDays: 6, yieldBias: 0.0},
	RegimeCrash:    {driftPerDay: -0.070, volPerDay: 0.080, minDays: 1, maxDays: 2, yieldBias: 0.08},
	RegimeRecovery: {driftPerDay: 0.020, volPerDay: 0.050, minDays: 2, maxDays: 4, yieldBias: 0.03},
}

// next regime transition weights.
var transitions = map[Regime][]struct {
	to Regime
	w  float64
}{
	RegimeBull:     {{RegimeChop, 4}, {RegimeBear, 2}, {RegimeCrash, 1.2}, {RegimeBull, 1}},
	RegimeBear:     {{RegimeChop, 3}, {RegimeCrash, 1.5}, {RegimeRecovery, 1.5}, {RegimeBull, 1}},
	RegimeChop:     {{RegimeBull, 3}, {RegimeBear, 3}, {RegimeChop, 1}},
	RegimeCrash:    {{RegimeRecovery, 4}, {RegimeBear, 2}},
	RegimeRecovery: {{RegimeBull, 3}, {RegimeChop, 2}},
}

// RegimeSpan is one contiguous regime.
type RegimeSpan struct {
	Start, End time.Time
	Regime     Regime
}

// Tick is one market observation.
type Tick struct {
	At     time.Time
	Regime Regime
	SOL    float64
	ETH    float64
	// APY per protocol, as a fraction.
	APY map[string]float64
}

// Market is a pre-generated price, yield and regime path. It is fully
// determined by its seed so a run can be replayed exactly.
type Market struct {
	Step    time.Duration
	Ticks   []Tick
	Regimes []RegimeSpan
}

// MarketConfig parameterises GenerateMarket.
type MarketConfig struct {
	Seed     uint64
	Start    time.Time
	Days     int
	Step     time.Duration
	SOLStart float64
	ETHStart float64
}

// protocols whose lending APY the market quotes.
var protocols = []string{"kamino", "marginfi", "aave_v3", "morpho"}

// protocol base APYs and how strongly they react to the regime.
var protocolBase = map[string]struct{ base, beta float64 }{
	"kamino":   {0.065, 1.2},
	"marginfi": {0.055, 1.0},
	"aave_v3":  {0.045, 0.7},
	"morpho":   {0.050, 0.9},
}

// GenerateMarket builds a regime-switching market: correlated SOL and ETH
// log-normal paths whose drift and volatility depend on a Markov regime,
// and lending APYs that mean-revert toward a regime-dependent level. The
// default calibration gives SOL about 3 to 4 percent daily volatility,
// in line with its 2024 to 2026 history.
func GenerateMarket(cfg MarketConfig) *Market {
	if cfg.Step <= 0 {
		cfg.Step = 15 * time.Minute
	}
	if cfg.SOLStart <= 0 {
		cfg.SOLStart = 180
	}
	if cfg.ETHStart <= 0 {
		cfg.ETHStart = 3400
	}
	rng := rand.New(rand.NewPCG(cfg.Seed, cfg.Seed^0x9e3779b97f4a7c15))
	stepsPerDay := int((24 * time.Hour) / cfg.Step)
	total := cfg.Days * stepsPerDay
	dt := 1.0 / float64(stepsPerDay)

	m := &Market{Step: cfg.Step}
	sol, eth := cfg.SOLStart, cfg.ETHStart
	apy := map[string]float64{}
	for _, p := range protocols {
		apy[p] = protocolBase[p].base
	}

	regime := RegimeChop
	regimeLeft := 2 * stepsPerDay
	spanStart := cfg.Start
	for i := 0; i < total; i++ {
		at := cfg.Start.Add(time.Duration(i) * cfg.Step)
		if regimeLeft <= 0 {
			m.Regimes = append(m.Regimes, RegimeSpan{Start: spanStart, End: at, Regime: regime})
			regime = nextRegime(rng, regime)
			p := regimes[regime]
			days := p.minDays + rng.IntN(p.maxDays-p.minDays+1)
			regimeLeft = days * stepsPerDay
			spanStart = at
		}
		regimeLeft--
		p := regimes[regime]

		z1 := rng.NormFloat64()
		z2 := 0.8*z1 + math.Sqrt(1-0.64)*rng.NormFloat64()
		sigma := p.volPerDay * math.Sqrt(dt)
		sol *= math.Exp((p.driftPerDay-0.5*p.volPerDay*p.volPerDay)*dt + sigma*z1)
		ethVol := 0.75 * p.volPerDay
		eth *= math.Exp((0.8*p.driftPerDay-0.5*ethVol*ethVol)*dt + ethVol*math.Sqrt(dt)*z2)

		snapshot := make(map[string]float64, len(protocols))
		for _, proto := range protocols {
			pb := protocolBase[proto]
			target := pb.base + pb.beta*p.yieldBias
			// Ornstein-Uhlenbeck pull toward the regime's level, with noise
			// and rare utilization spikes.
			apy[proto] += 3*(target-apy[proto])*dt + 0.02*math.Sqrt(dt)*rng.NormFloat64()
			if rng.Float64() < 0.002 {
				apy[proto] += 0.04 + 0.06*rng.Float64()
			}
			if apy[proto] < 0.005 {
				apy[proto] = 0.005
			}
			snapshot[proto] = apy[proto]
		}
		m.Ticks = append(m.Ticks, Tick{At: at, Regime: regime, SOL: sol, ETH: eth, APY: snapshot})
	}
	end := cfg.Start.Add(time.Duration(total) * cfg.Step)
	m.Regimes = append(m.Regimes, RegimeSpan{Start: spanStart, End: end, Regime: regime})
	return m
}

func nextRegime(rng *rand.Rand, cur Regime) Regime {
	opts := transitions[cur]
	total := 0.0
	for _, o := range opts {
		total += o.w
	}
	x := rng.Float64() * total
	for _, o := range opts {
		x -= o.w
		if x <= 0 {
			return o.to
		}
	}
	return opts[len(opts)-1].to
}

// Index returns the tick index at or before t.
func (m *Market) Index(t time.Time) int {
	if len(m.Ticks) == 0 {
		return 0
	}
	i := int(t.Sub(m.Ticks[0].At) / m.Step)
	if i < 0 {
		return 0
	}
	if i >= len(m.Ticks) {
		return len(m.Ticks) - 1
	}
	return i
}

// Price returns the USD price of SOL or ETH at tick i.
func (m *Market) Price(i int, asset string) float64 {
	t := m.Ticks[i]
	if asset == "ETH" || asset == "WETH" {
		return t.ETH
	}
	return t.SOL
}
