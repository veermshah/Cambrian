package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"

	"github.com/veermshah/cambrian/internal/agent"
	"github.com/veermshah/cambrian/internal/agent/tasks"
	"github.com/veermshah/cambrian/internal/llm"
	"github.com/veermshah/cambrian/internal/orchestrator"
	"github.com/veermshah/cambrian/internal/runtime"
)

const (
	// defaultPaperNotionalUSD is what each agent paper-trades with, the
	// simulator's starting capital.
	defaultPaperNotionalUSD = 1000
	// defaultMaxPopulation keeps the swarm inside a free host's memory.
	defaultMaxPopulation = 16
	// defaultMinPopulation is when new founders arrive.
	defaultMinPopulation = 6
	// promoteAfterEpochs is a newborn's trial before it may breed.
	promoteAfterEpochs = 3
	// defaultLiveSpendCapUSD is the monthly LLM cap when
	// LLM_SPEND_CAP_USD is unset.
	defaultLiveSpendCapUSD = 20
	// epochWarmup gives agents a few ticks after a boot, so an overdue
	// epoch settles on fresh prices.
	epochWarmup = 2 * time.Minute
	// epochPoll is how often the schedule is checked.
	epochPoll = time.Minute
)

// epochCadence returns the time between epochs. A day matches the
// simulator, whose rent and five-losing-epochs rule are both per day;
// EPOCH_INTERVAL overrides it.
func epochCadence() time.Duration {
	if d := envDuration("EPOCH_INTERVAL", 0); d > 0 {
		return d
	}
	return 24 * time.Hour
}

// epochScheduler runs epochs on wall-clock time. The schedule lives in
// Postgres, not in a ticker, because a free host restarts the process
// many times a day: an epoch is due once a cadence has passed since the
// last one started (or since the first ledger opened), and one that came
// due while the host slept runs right after the next boot.
type epochScheduler struct {
	pool    epochPool
	log     *zap.Logger
	cadence time.Duration
	warmup  time.Duration
	poll    time.Duration
	// run executes the epoch with the given id.
	run func(ctx context.Context, epochID string) error
}

func (s *epochScheduler) loop(ctx context.Context) error {
	wait := s.warmup
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(wait):
		}
		wait = s.poll
		s.runIfDue(ctx)
	}
}

func (s *epochScheduler) runIfDue(ctx context.Context) {
	epochCtx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	id, err := claimEpoch(epochCtx, s.pool, s.cadence)
	if errors.Is(err, errNotDue) {
		return
	}
	if err != nil {
		s.log.Warn("swarm.epoch.claim_failed", zap.Error(err))
		return
	}
	started := time.Now()
	if err := s.run(epochCtx, id); err != nil {
		s.log.Error("swarm.epoch.failed", zap.String("epoch_id", id), zap.Duration("dur", time.Since(started)), zap.Error(err))
	}
}

// epochPool is the tiny pgx surface claimEpoch uses. Decoupled so tests
// can drive the scheduler with a fake.
type epochPool interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

var errNotDue = errors.New("epoch not due")

// claimEpoch inserts the next epoch row and returns its id, or errNotDue.
// The due check and the insert are one statement, and epoch_number is
// unique, so two overlapping processes (a deploy) cannot both run it.
func claimEpoch(ctx context.Context, pool epochPool, cadence time.Duration) (string, error) {
	const q = `
        INSERT INTO epochs (epoch_number, started_at, ended_at, total_agents, treasury_balance, total_pnl)
        SELECT (SELECT COALESCE(MAX(epoch_number), 0) + 1 FROM epochs), now(), now(),
               (SELECT COUNT(*) FROM agents WHERE status = 'active' AND name NOT LIKE 'root\_treasury\_%'), 0, 0
        WHERE COALESCE(
                (SELECT MAX(started_at) FROM epochs),
                (SELECT MIN(settled_at) FROM agents)
              ) <= now() - make_interval(secs => $1::float8)
        RETURNING id
    `
	var id string
	err := pool.QueryRow(ctx, q, cadence.Seconds()).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errNotDue
	}
	return id, err
}

// founderNiche is one kind of agent the swarm can restart from.
type founderNiche struct{ task, chain string }

func founderNiches() []founderNiche {
	out := []founderNiche{
		{"cross_chain_yield", "solana"}, {"cross_chain_yield", "base"},
		{"liquidity_provision", "solana"}, {"liquidity_provision", "base"},
		{"momentum", "solana"}, {"momentum", "base"},
	}
	// Without lending scans a liquidation hunter can only starve.
	if os.Getenv("LENDING_SCAN") != "off" {
		out = append(out, founderNiche{"liquidation_hunting", "solana"}, founderNiche{"liquidation_hunting", "base"})
	}
	return out
}

// foundersNeeded picks niches for new founders when the living fall below
// min: the emptiest kinds first, so a thinned swarm regains variety.
func foundersNeeded(living []founderNiche, niches []founderNiche, min int) []founderNiche {
	count := map[founderNiche]int{}
	for _, n := range living {
		count[n]++
	}
	var out []founderNiche
	for len(niches) > 0 && len(living)+len(out) < min {
		best := niches[0]
		for _, n := range niches[1:] {
			if count[n] < count[best] {
				best = n
			}
		}
		count[best]++
		out = append(out, best)
	}
	return out
}

// founders tops the swarm up from default genomes after an epoch.
type founders struct {
	living  func(ctx context.Context) ([]founderNiche, error)
	spawner *runtime.LifecycleManager
	wallets runtime.WalletFactory
	min     int
}

func (f founders) topUp(ctx context.Context, epochID string) (int, error) {
	living, err := f.living(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	for i, niche := range foundersNeeded(living, founderNiches(), f.min) {
		w, err := f.wallets(niche.chain)
		if err != nil {
			return n, err
		}
		row, err := runtime.AgentRowFromGenome(agent.AgentGenome{
			Name:                      fmt.Sprintf("%s-%s-f%s%d", shortTask(niche.task), niche.chain, shortID(epochID), i),
			TaskType:                  niche.task,
			Chain:                     niche.chain,
			StrategyConfig:            tasks.DefaultConfig(niche.task, niche.chain),
			StrategistPrompt:          "You are a " + niche.task + " strategist. Change little, and only when the numbers call for it.",
			StrategistModel:           llm.DefaultStrategistModel,
			StrategistIntervalSeconds: 14400,
		}, w)
		if err != nil {
			return n, err
		}
		row.NodeClass = "funded"
		if _, err := f.spawner.Spawn(ctx, row, "founder: swarm below minimum population"); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

func shortTask(t string) string {
	switch t {
	case "cross_chain_yield":
		return "yield"
	case "liquidity_provision":
		return "lp"
	case "liquidation_hunting":
		return "liq"
	}
	return "momo"
}

func shortID(id string) string {
	if len(id) > 4 {
		return id[:4]
	}
	return id
}

// liveReproduction tunes breeding for paper agents holding about $1,000,
// as internal/sim does.
func liveReproduction() orchestrator.ReproductionConfig {
	c := orchestrator.DefaultReproductionConfig()
	c.FitnessTemperatureUSD = 3
	c.MaxProposalsPerEpoch = 2
	return c
}

// liveLifecyclePolicy adapts the production thresholds to a host that
// sleeps. A stale heartbeat only means the process was down, so it takes
// three days to count as death. "Solvent but weak" pausing is off: it
// would stop an agent from trading and so from ever earning its way back;
// rent and the losing streak already remove agents that do not earn.
func liveLifecyclePolicy() orchestrator.LifecyclePolicyConfig {
	c := orchestrator.DefaultLifecyclePolicyConfig()
	c.HeartbeatGracePeriod = 72 * time.Hour
	c.WeakNetProfitThresholdUSD = -1e12
	return c
}

func envInt(name string, def int) int {
	if n, err := strconv.Atoi(os.Getenv(name)); err == nil && n > 0 {
		return n
	}
	return def
}
