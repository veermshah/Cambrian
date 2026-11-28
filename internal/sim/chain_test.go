package sim

import (
	"context"
	"testing"
	"time"

	"github.com/veermshah/cambrian/internal/chain"
)

func TestSimChainLoansGoUnderwaterAndCanBeTakenOnce(t *testing.T) {
	m := GenerateMarket(MarketConfig{Seed: 3, Start: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Days: 40})
	c := NewSimChain("solana", m, 9)
	ctx := context.Background()
	underwater := 0
	var first *chain.LendingPosition
	for i := range m.Ticks {
		c.Advance(i)
		for _, p := range []string{"kamino", "marginfi"} {
			ps, _ := c.GetLendingPositions(ctx, p)
			for k := range ps {
				if ps[k].HealthFactor < 1 {
					underwater++
					if first == nil {
						pos := ps[k]
						first = &pos
					}
				}
			}
		}
		if first != nil {
			break
		}
	}
	if first == nil {
		t.Fatal("no loan ever fell under water in 40 days")
	}
	w := &chain.Wallet{Address: "a"}
	res, _ := c.ExecuteLiquidation(ctx, first, w)
	if !res.Success {
		t.Fatalf("first liquidation failed: %s", res.ErrorMsg)
	}
	res, _ = c.ExecuteLiquidation(ctx, first, &chain.Wallet{Address: "b"})
	if res.Success {
		t.Fatal("a loan was liquidated twice")
	}
	if g := c.DrainCosts(); g["a"] == 0 || g["b"] == 0 {
		t.Fatalf("both attempts should pay gas, got %v", g)
	}
}

func TestMarketIsDeterministic(t *testing.T) {
	cfg := MarketConfig{Seed: 5, Start: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Days: 5}
	a, b := GenerateMarket(cfg), GenerateMarket(cfg)
	if a.Ticks[len(a.Ticks)-1].SOL != b.Ticks[len(b.Ticks)-1].SOL {
		t.Fatal("same seed produced different markets")
	}
}
