package main

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"

	"github.com/veermshah/cambrian/internal/orchestrator"
)

func TestEpochCadence_DefaultAndOverride(t *testing.T) {
	t.Setenv("EPOCH_INTERVAL", "")
	if got := epochCadence(); got != 24*time.Hour {
		t.Errorf("default = %v, want 24h", got)
	}
	t.Setenv("EPOCH_INTERVAL", "30s")
	if got := epochCadence(); got != 30*time.Second {
		t.Errorf("override = %v", got)
	}
	// Invalid → fall back to default.
	t.Setenv("EPOCH_INTERVAL", "not-a-duration")
	if got := epochCadence(); got != 24*time.Hour {
		t.Errorf("invalid override should fall back: %v", got)
	}
}

func TestBreakerAdapter_TripsAtFiftyPercent(t *testing.T) {
	b := breakerAdapter{}
	if got := b.EvaluateEpoch(orchestrator.EpochBreakerOutcome{FundedNodes: 4, NodesHitStopLoss: 1}); got != "" {
		t.Errorf("25%% stop-out: trip=%q, want untripped", got)
	}
	if got := b.EvaluateEpoch(orchestrator.EpochBreakerOutcome{FundedNodes: 4, NodesHitStopLoss: 2}); got != "mass_stop_out" {
		t.Errorf("50%% stop-out: trip=%q, want mass_stop_out", got)
	}
	if got := b.EvaluateEpoch(orchestrator.EpochBreakerOutcome{FundedNodes: 0, NodesHitStopLoss: 0}); got != "" {
		t.Errorf("no funded: trip=%q, want untripped", got)
	}
	if b.Halted() {
		t.Error("Halted should always be false — runtime breaker is source of truth")
	}
}

// fakePoolRow + fakeEpochPool let us drive seedEpochRow without a DB.
type fakeEpochPool struct {
	nextID  string
	scanErr error
	calls   atomic.Int32
}

type fakeRow struct {
	id  string
	err error
}

func (r fakeRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	if len(dest) > 0 {
		if p, ok := dest[0].(*string); ok {
			*p = r.id
		}
	}
	return nil
}

func (f *fakeEpochPool) QueryRow(_ context.Context, _ string, _ ...any) pgx.Row {
	f.calls.Add(1)
	return fakeRow{id: f.nextID, err: f.scanErr}
}

func TestClaimEpoch(t *testing.T) {
	ctx := context.Background()
	if id, err := claimEpoch(ctx, &fakeEpochPool{nextID: "epoch-1"}, time.Hour); err != nil || id != "epoch-1" {
		t.Errorf("due: id=%q err=%v", id, err)
	}
	if _, err := claimEpoch(ctx, &fakeEpochPool{scanErr: pgx.ErrNoRows}, time.Hour); !errors.Is(err, errNotDue) {
		t.Errorf("no row back means not due, got %v", err)
	}
	if _, err := claimEpoch(ctx, &fakeEpochPool{scanErr: errors.New("db down")}, time.Hour); err == nil || errors.Is(err, errNotDue) {
		t.Errorf("real errors must surface, got %v", err)
	}
}

func TestEpochScheduler_RunsOnlyClaimedEpochs(t *testing.T) {
	for _, c := range []struct {
		pool *fakeEpochPool
		want int
	}{
		{&fakeEpochPool{nextID: "epoch-1"}, 1},
		{&fakeEpochPool{scanErr: pgx.ErrNoRows}, 0},
	} {
		ran := 0
		s := &epochScheduler{pool: c.pool, log: zap.NewNop(), cadence: time.Hour,
			run: func(_ context.Context, id string) error { ran++; return nil }}
		s.runIfDue(context.Background())
		if ran != c.want {
			t.Errorf("ran %d epochs, want %d", ran, c.want)
		}
	}
}

func TestFoundersNeeded_FillsEmptiestNichesFirst(t *testing.T) {
	a, b, c := founderNiche{"momentum", "solana"}, founderNiche{"momentum", "base"}, founderNiche{"cross_chain_yield", "base"}
	got := foundersNeeded([]founderNiche{a, a, b}, []founderNiche{a, b, c}, 5)
	if len(got) != 2 || got[0] != c || got[1] != b {
		t.Errorf("got %v", got)
	}
	if got := foundersNeeded([]founderNiche{a, a, b}, []founderNiche{a, b, c}, 3); len(got) != 0 {
		t.Errorf("at the minimum no founders are needed, got %v", got)
	}
}

func TestEventBusAdapter_Forwards(t *testing.T) {
	rdb := newFakeRedis()
	bus := eventBusAdapter{rdb: rdb}
	if err := bus.Publish(context.Background(), "events:test", []byte("hi")); err != nil {
		t.Fatal(err)
	}
	if got := rdb.lastChannel; got != "events:test" {
		t.Errorf("channel = %q", got)
	}
	if got := string(rdb.lastPayload); got != "hi" {
		t.Errorf("payload = %q", got)
	}
}
