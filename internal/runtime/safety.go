package runtime

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/veermshah/cambrian/internal/agent"
	"github.com/veermshah/cambrian/internal/redis"
)

// KillSwitchKey is the Redis key that halts all trading while it holds a
// non-empty value. cmd/killswitch sets and clears it; the loss stop sets
// it too. It lives in Redis, not process memory, so a halt survives a
// restart and every swarm process sharing the Redis sees it.
const KillSwitchKey = "cambrian:kill_switch"

// SafetyGuard enforces the two hard stops a real-money run needs: a
// manual kill switch and a global loss stop. Both work by tripping the
// circuit breaker, which every node runner checks before each tick, and
// the guard keeps the breaker tripped (no 2h auto-reset) for as long as
// the switch is on. Turning the switch off is always a human action.
type SafetyGuard struct {
	Breaker *CircuitBreaker
	Bus     redis.Client
	// NetPnL returns the swarm's total net P&L in USD. Nil disables the
	// loss stop.
	NetPnL func(ctx context.Context) (float64, error)
	// MaxLossUSD is the loss at which the guard turns the kill switch on
	// (positive number; 0 disables).
	MaxLossUSD float64
	Interval   time.Duration
	Log        agent.Logger
}

// Run polls until ctx ends.
func (g *SafetyGuard) Run(ctx context.Context) error {
	interval := g.Interval
	if interval <= 0 {
		interval = 5 * time.Second
	}
	tk := time.NewTicker(interval)
	defer tk.Stop()
	for {
		g.Check(ctx)
		select {
		case <-ctx.Done():
			return nil
		case <-tk.C:
		}
	}
}

// Check runs one pass: loss stop first, then apply the switch.
func (g *SafetyGuard) Check(ctx context.Context) {
	if g.NetPnL != nil && g.MaxLossUSD > 0 {
		if net, err := g.NetPnL(ctx); err == nil && net <= -g.MaxLossUSD {
			reason := fmt.Sprintf("loss stop: swarm net %.2f USD reached the -%.2f USD limit", net, g.MaxLossUSD)
			if on, _ := KillSwitchOn(ctx, g.Bus); on == "" {
				if err := g.Bus.Set(ctx, KillSwitchKey, reason, 0); err == nil && g.Log != nil {
					g.Log.Warnw("safety_loss_stop", "net_pnl_usd", net, "limit_usd", g.MaxLossUSD)
				}
			}
		}
	}
	reason, err := KillSwitchOn(ctx, g.Bus)
	if err != nil {
		// Fail closed: if the switch can't be read, stop trading.
		g.Breaker.Trip(BreakerReasonManualOverride)
		if g.Log != nil {
			g.Log.Warnw("safety_switch_unreadable", "error", err.Error())
		}
		return
	}
	switch {
	case reason != "":
		g.Breaker.Trip(BreakerReasonManualOverride) // refreshes, so no auto-reset
	case g.Breaker.Halted() && g.Breaker.Reason() == BreakerReasonManualOverride:
		g.Breaker.Reset()
	}
}

// KillSwitchOn returns the switch's reason, or "" when it is off.
func KillSwitchOn(ctx context.Context, bus redis.Client) (string, error) {
	v, ok, err := bus.Get(ctx, KillSwitchKey)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", nil
	}
	return strings.TrimSpace(v), nil
}
