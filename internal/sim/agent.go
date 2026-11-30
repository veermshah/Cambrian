package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/veermshah/cambrian/internal/agent"
	"github.com/veermshah/cambrian/internal/agent/tasks"
	"github.com/veermshah/cambrian/internal/chain"
	"github.com/veermshah/cambrian/internal/db"
)

// executionCostRate is charged on the notional of every swap-like trade
// (momentum entries and exits, LP opens and closes): a 0.30 % DEX fee
// plus 0.05 % slippage. The tasks themselves trade frictionlessly, so
// the ledger adds it.
const executionCostRate = 0.0035

// rentPerDayUSD is each agent's infra cost per simulated day.
const rentPerDayUSD = 0.05

// simAgent is one living or dead agent in a run.
type simAgent struct {
	rec    *AgentRecord
	genome agent.AgentGenome
	wallet *chain.Wallet
	task   tasks.Task
	strat  *agent.Strategist
	store  *decisionStore

	genus int // index into genera, inherited from the first parent

	nextStrategist time.Time
	status         string // active | paused | dead
	verdict        string

	// Ledger.
	capital       float64 // starting capital
	balance       float64 // capital + cumulative net, what kill rules see
	peakBalance   float64
	lastEquity    float64 // task equity at the end of the previous epoch
	llmSinceEpoch float64
	execSince     float64
	epochNets     []float64 // per epoch alive, for the trailing window
	profitable    int
	losing        int
	consecLosing  int
	liqPnL        float64 // cumulative liquidation P&L (task keeps no cash for it)
	wins, closed  int
}

// decisionStore captures strategist decisions in memory.
type decisionStore struct {
	mu   sync.Mutex
	rows []db.StrategistDecision
}

func (s *decisionStore) LogStrategistDecision(_ context.Context, d db.StrategistDecision) error {
	s.mu.Lock()
	s.rows = append(s.rows, d)
	s.mu.Unlock()
	return nil
}

func (s *decisionStore) drain() []db.StrategistDecision {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.rows
	s.rows = nil
	return out
}

// buildTask constructs the task for a genome against the shared chains,
// seeded with capital.
func buildTask(g agent.AgentGenome, clients map[string]chain.ChainClient, wallets map[string]*chain.Wallet, now func() time.Time, capital float64) (tasks.Task, error) {
	raw, err := json.Marshal(g.StrategyConfig)
	if err != nil {
		return nil, err
	}
	var t tasks.Task
	switch g.TaskType {
	case "momentum":
		var cfg tasks.MomentumConfig
		if err := json.Unmarshal(raw, &cfg); err != nil {
			return nil, fmt.Errorf("momentum config: %w", err)
		}
		m, err := tasks.NewMomentum(tasks.MomentumDeps{Clients: clients, Wallets: wallets, Now: now}, cfg)
		if err != nil {
			return nil, err
		}
		m.SeedFreeCapital(capital)
		t = m
	case "liquidity_provision":
		var cfg tasks.LiquidityProvisionConfig
		if err := json.Unmarshal(raw, &cfg); err != nil {
			return nil, fmt.Errorf("lp config: %w", err)
		}
		l, err := tasks.NewLiquidityProvision(tasks.LiquidityProvisionDeps{Clients: clients, Wallets: wallets, Now: now}, cfg)
		if err != nil {
			return nil, err
		}
		l.SeedFreeCapital(capital)
		t = l
	case "liquidation_hunting":
		var cfg tasks.LiquidationHuntingConfig
		if err := json.Unmarshal(raw, &cfg); err != nil {
			return nil, fmt.Errorf("liquidation config: %w", err)
		}
		l, err := tasks.NewLiquidationHunting(tasks.LiquidationHuntingDeps{Clients: clients, Wallets: wallets, Now: now}, cfg)
		if err != nil {
			return nil, err
		}
		l.SeedFreeCapital(capital)
		t = l
	case "cross_chain_yield":
		var cfg tasks.CrossChainYieldConfig
		if err := json.Unmarshal(raw, &cfg); err != nil {
			return nil, fmt.Errorf("yield config: %w", err)
		}
		c, err := tasks.NewCrossChainYield(tasks.CrossChainYieldDeps{Clients: clients, Wallets: wallets, Now: now}, cfg)
		if err != nil {
			return nil, err
		}
		c.SeedFreeCapital(capital)
		t = c
	default:
		return nil, fmt.Errorf("unknown task type %q", g.TaskType)
	}
	return t, nil
}

// taskEquity is the task's own view of its money: free capital plus open
// positions. Liquidation hunting keeps no cash for its bonuses, so its
// realized P&L is added on top.
func taskEquity(ctx context.Context, t tasks.Task, liqPnL float64) float64 {
	state, _ := t.GetStateSummary(ctx)
	free, _ := num(state, "free_capital_usd")
	pos, _ := t.GetPositionValue(ctx)
	return free + pos + liqPnL
}

// tradeCost is the execution cost the ledger charges for a trade.
func tradeCost(tr tasks.Trade) float64 {
	switch tr.TradeType {
	case "liquidation", "yield_enter", "yield_exit", "bridge":
		return 0 // gas is charged by the chain; bridge cost already paid by the task
	case "lp_open", "lp_close":
		// Entering or leaving a two-sided position swaps about half of it.
		return tr.AmountIn * executionCostRate / 2
	}
	return tr.AmountIn * executionCostRate
}
