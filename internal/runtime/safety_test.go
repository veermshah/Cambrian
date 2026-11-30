package runtime

import (
	"context"
	"testing"
	"time"

	"github.com/veermshah/cambrian/internal/redis"
)

func newGuard(net float64, max float64) (*SafetyGuard, *redis.FakeRedis) {
	bus := redis.NewFake()
	b := NewCircuitBreaker(BreakerConfig{Cooldown: time.Hour})
	return &SafetyGuard{
		Breaker: b, Bus: bus, MaxLossUSD: max,
		NetPnL: func(context.Context) (float64, error) { return net, nil },
	}, bus
}

func TestSafety_KillSwitchHaltsAndReleases(t *testing.T) {
	ctx := context.Background()
	g, bus := newGuard(0, 5)
	g.Check(ctx)
	if g.Breaker.Halted() {
		t.Fatal("should not halt with the switch off")
	}
	_ = bus.Set(ctx, KillSwitchKey, "manual: testing", 0)
	g.Check(ctx)
	if !g.Breaker.Halted() {
		t.Fatal("switch on must halt trading")
	}
	_ = bus.Set(ctx, KillSwitchKey, "", 0)
	g.Check(ctx)
	if g.Breaker.Halted() {
		t.Fatal("switch off must release a manual halt")
	}
}

func TestSafety_LossStopLatches(t *testing.T) {
	ctx := context.Background()
	g, bus := newGuard(-5.01, 5)
	g.Check(ctx)
	if !g.Breaker.Halted() {
		t.Fatal("loss beyond the limit must halt")
	}
	reason, _ := KillSwitchOn(ctx, bus)
	if reason == "" {
		t.Fatal("loss stop must turn the persistent switch on")
	}
	// P&L recovering does not release it; only a human clears the switch.
	g.NetPnL = func(context.Context) (float64, error) { return 10, nil }
	g.Check(ctx)
	if !g.Breaker.Halted() {
		t.Fatal("loss stop must stay latched until cleared by hand")
	}
}

func TestSafety_LossWithinLimitTrades(t *testing.T) {
	g, _ := newGuard(-4.99, 5)
	g.Check(context.Background())
	if g.Breaker.Halted() {
		t.Fatal("loss inside the limit should not halt")
	}
}
