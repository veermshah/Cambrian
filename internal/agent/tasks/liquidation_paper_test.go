package tasks

import (
	"context"
	"testing"
	"time"

	"github.com/veermshah/cambrian/internal/chain"
)

func TestLH_ReadOnlyBooksPaperLiquidationAtExpectedValue(t *testing.T) {
	fake := chain.NewFake("solana", "SOL")
	fake.WithLendingPosition("marginfi", atRiskPosition(1000, 500, 0.9))
	cfg := baseCfg()
	task, err := NewLiquidationHunting(LiquidationHuntingDeps{
		Clients: map[string]chain.ChainClient{cfg.Chain: chain.ReadOnly(fake)},
		Wallets: map[string]*chain.Wallet{cfg.Chain: {Chain: cfg.Chain, Address: "w"}},
		Now:     func() time.Time { return time.Date(2026, 6, 8, 12, 0, 0, 0, time.UTC) },
	}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	task.SeedFreeCapital(10_000)
	trades, err := task.RunTick(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(trades) != 1 {
		t.Fatalf("want 1 paper trade, got %d", len(trades))
	}
	tr := trades[0]
	if !tr.IsPaperTrade || tr.TxSignature != "" {
		t.Fatalf("read-only trade must be paper with no signature: %+v", tr)
	}
	full, _ := tr.Metadata["full_bonus_usd"].(float64)
	if full <= 0 || tr.PnL != full*paperCaptureShare {
		t.Fatalf("paper PnL %v should be %v of the full bonus %v", tr.PnL, paperCaptureShare, full)
	}
}
