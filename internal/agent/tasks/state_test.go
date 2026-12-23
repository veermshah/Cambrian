package tasks

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/veermshah/cambrian/internal/chain"
)

// A restart must not change what an agent holds or what it is worth.
func TestPersistentTasks_RoundTrip(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	clients := map[string]chain.ChainClient{"solana": chain.NewFake("solana", "SOL")}

	mk := func() []Persistent {
		m, err := NewMomentum(MomentumDeps{Clients: clients, Now: clock}, MomentumConfig{Chain: "solana", TokenPair: "USDC/SOL"})
		if err != nil {
			t.Fatal(err)
		}
		m.position = &momentumPosition{OpenedAt: now, EntryPrice: 100, StopPrice: 95, SizeUSD: 500, Units: 5}
		m.freeCapital = 500
		m.pushSampleLocked(priceSample{At: now, Price: 110})
		l, err := NewLiquidityProvision(LiquidityProvisionDeps{Clients: clients, Now: clock}, LiquidityProvisionConfig{Chain: "solana", TokenPair: "USDC/SOL", PoolAddress: "p"})
		if err != nil {
			t.Fatal(err)
		}
		l.freeCapital, l.lastPrice = 1000, 100
		l.openPosition(now, 100)
		l.position.FeesEarned, l.lastPrice = 12, 104
		h, err := NewLiquidationHunting(LiquidationHuntingDeps{Clients: clients, Now: clock}, LiquidationHuntingConfig{Chain: "solana", Protocols: []string{"kamino"}})
		if err != nil {
			t.Fatal(err)
		}
		h.freeCapital, h.earnedUSD = 1000, 7
		y, err := NewCrossChainYield(CrossChainYieldDeps{Clients: clients, Now: clock}, CrossChainYieldConfig{PrimaryChain: "solana", AllowedProtocols: []string{"kamino"}})
		if err != nil {
			t.Fatal(err)
		}
		y.freeCapital = 400
		y.allocation["kamino"] = positionState{Chain: "solana", Asset: "USDC", ValueUSD: 600, APY: 0.05, OpenedAt: now}
		y.lastAccrual = now
		return []Persistent{m, l, h, y}
	}
	fresh, _ := NewMomentum(MomentumDeps{Clients: clients, Now: clock}, MomentumConfig{Chain: "solana", TokenPair: "USDC/SOL"})
	if err := fresh.RestoreState([]byte(`{"config":{}}`)); err == nil {
		t.Error("a state with an invalid config must be refused")
	}

	saved, blank := mk(), mk()
	want := []float64{1050, 0, 1007, 1000}
	want[1] = 1000*(1+ImpermanentLoss(100, 104)) + 12
	for i, p := range saved {
		raw, err := p.SaveState()
		if err != nil {
			t.Fatal(err)
		}
		if tr, err := blank[i].(Task).CloseAllPositions(context.Background()); err != nil {
			t.Fatal(tr, err)
		}
		if err := blank[i].RestoreState(raw); err != nil {
			t.Fatal(err)
		}
		if got := blank[i].EquityUSD(); math.Abs(got-want[i]) > 1e-9 || got != p.EquityUSD() {
			t.Errorf("task %d: equity %v after restore, %v before, want %v", i, got, p.EquityUSD(), want[i])
		}
	}

	// Supplied money earns while the host sleeps; an unwatched LP range
	// does not.
	now = now.Add(365 * 24 * time.Hour)
	y := blank[3].(*CrossChainYield)
	y.accrueLocked(now)
	if got := y.EquityUSD(); math.Abs(got-1030) > 1e-6 {
		t.Errorf("a year at 5%% on $600: equity %v, want 1030", got)
	}
	l := blank[1].(*LiquidityProvision)
	l.accrueFeesLocked(now)
	if l.position.FeesEarned != 12 {
		t.Errorf("LP earned fees while asleep: %v", l.position.FeesEarned)
	}
}

func TestExecutionCostUSD_UsesDollarNotional(t *testing.T) {
	near := func(got, want float64) bool { return math.Abs(got-want) < 1e-9 }
	if got := ExecutionCostUSD(Trade{TradeType: "momentum_exit", AmountIn: 5, AmountOut: 1000}); !near(got, 3.5) {
		t.Errorf("exit = %v, want 3.5 (0.35%% of $1000, not of 5 SOL)", got)
	}
	if got := ExecutionCostUSD(Trade{TradeType: "lp_open", AmountIn: 1000}); !near(got, 1.75) {
		t.Errorf("lp_open = %v, want 1.75", got)
	}
	if got := ExecutionCostUSD(Trade{TradeType: "yield_enter", AmountIn: 1000}); got != 0 {
		t.Errorf("yield_enter = %v, want 0", got)
	}
}

type stubLive struct {
	chain.ChainClient
	quote chain.Quote
	rates map[string][]chain.YieldRate
	fail  string
}

func (s stubLive) GetQuote(context.Context, string, string, float64) (*chain.Quote, error) {
	q := s.quote
	return &q, nil
}

func (s stubLive) GetYieldRates(_ context.Context, ps []string) ([]chain.YieldRate, error) {
	if ps[0] == s.fail {
		return nil, context.DeadlineExceeded
	}
	return s.rates[ps[0]], nil
}

func TestLiveClients(t *testing.T) {
	ctx := context.Background()
	c := LiveClients(map[string]chain.ChainClient{"solana": stubLive{
		quote: chain.Quote{Price: 0.01},
		rates: map[string][]chain.YieldRate{"kamino": {
			{Protocol: "kamino", Asset: "USDC", APY: 0.06, TVL: 5e7},
			{Protocol: "kamino", Asset: "USDT", APY: 1.68, TVL: 5e7}, // broken oracle
			{Protocol: "kamino", Asset: "USDS", APY: 0.30, TVL: 5e3}, // dust
			{Protocol: "kamino", Asset: "SOL", APY: 0.08, TVL: 5e8},  // not dollars
		}},
		fail: "marginfi",
	}})["solana"]

	q, err := c.GetQuote(ctx, "USDC", "SOL", 1)
	if err != nil || math.Abs(q.Price-100) > 1e-9 {
		t.Errorf("0.01 SOL per USDC should read as $100 per SOL, got %v %v", q, err)
	}
	if q, _ := c.GetQuote(ctx, "SOL", "USDC", 1); q.Price != 0.01 {
		t.Errorf("asset to stable is already in dollars, got %v", q.Price)
	}
	rates, err := c.GetYieldRates(ctx, []string{"marginfi", "kamino"})
	if err != nil || len(rates) != 1 || rates[0].Asset != "USDC" || rates[0].APY != 0.06 {
		t.Errorf("rates = %v, %v", rates, err)
	}
	if _, err := c.GetYieldRates(ctx, []string{"marginfi"}); err == nil {
		t.Error("every protocol down is an error")
	}
}
