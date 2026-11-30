package sim

import (
	"context"
	"testing"
	"time"

	"github.com/veermshah/cambrian/internal/chain"
)

func TestLiquidationHunterTradesOnSimChain(t *testing.T) {
	m := GenerateMarket(MarketConfig{Seed: 3, Start: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Days: 40})
	c := NewSimChain("solana", m, 9)
	var now time.Time
	g := seedGenome(Seed{"liq", "liquidation_hunting", "solana", "claude-haiku-5-5"})
	task, err := buildTask(g, map[string]chain.ChainClient{"solana": c, "base": NewSimChain("base", m, 1)},
		map[string]*chain.Wallet{"solana": {Address: "x"}, "base": {Address: "x"}}, func() time.Time { return now }, 1000)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for i := range m.Ticks {
		now = m.Ticks[i].At
		c.Advance(i)
		trs, err := task.RunTick(context.Background())
		if err != nil && i < 5 {
			t.Logf("tick %d err %v", i, err)
		}
		n += len(trs)
	}
	if n == 0 {
		t.Fatal("liquidation hunter never traded")
	}
	t.Logf("liquidations: %d", n)
}
