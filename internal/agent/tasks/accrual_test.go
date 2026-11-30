package tasks

import (
	"context"
	"math"
	"testing"
	"time"
)

func TestCrossChainYield_PositionsAccrueAPY(t *testing.T) {
	task, _, _, clk := newTestCCY(t)
	ctx := context.Background()
	if _, err := task.RunTick(ctx); err != nil { // opens positions at 5 % APY
		t.Fatalf("first tick: %v", err)
	}
	before, _ := task.GetPositionValue(ctx)
	if before <= 0 {
		t.Fatalf("expected open positions, value = %v", before)
	}
	clk.Advance(365 * 24 * time.Hour / 12) // one month
	if _, err := task.RunTick(ctx); err != nil {
		t.Fatalf("second tick: %v", err)
	}
	after, _ := task.GetPositionValue(ctx)
	want := before * (1 + 0.05/12)
	if math.Abs(after-want) > 0.01 {
		t.Fatalf("value after a month = %.4f, want %.4f", after, want)
	}
}

func TestLP_EarnsFeesOnlyInRange(t *testing.T) {
	task, sol, clk := newTestLP(t, 100.0)
	ctx := context.Background()
	if _, err := task.RunTick(ctx); err != nil { // open at 100, band 95–105
		t.Fatalf("open: %v", err)
	}
	clk.Advance(24 * time.Hour)
	if _, err := task.RunTick(ctx); err != nil {
		t.Fatalf("tick: %v", err)
	}
	// 1000 × 0.3 % × 0.10 turnover × 10x concentration × 1 day = $3.
	if got := task.position.FeesEarned; math.Abs(got-3.0) > 1e-6 {
		t.Fatalf("fees after one in-range day = %v, want 3", got)
	}

	// Price leaves the band (drift 2 % < rebalance threshold is not
	// enough, so jump to 106 with a wide threshold to stay open).
	task.cfg.RebalanceThresholdPct = 0.5
	stagePrice(sol, 106)
	clk.Advance(time.Minute)
	_, _ = task.RunTick(ctx) // observes the out-of-range price
	earned := task.position.FeesEarned
	clk.Advance(24 * time.Hour)
	_, _ = task.RunTick(ctx)
	if task.position.FeesEarned != earned {
		t.Fatalf("earned fees out of range: %v → %v", earned, task.position.FeesEarned)
	}
}
