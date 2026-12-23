package tasks

import (
	"encoding/json"
	"fmt"
	"time"
)

// Persistent is implemented by tasks whose positions survive a restart.
// The runtime saves the state while an agent runs and restores it at the
// next boot, so an agent on a host that sleeps keeps holding what it held
// instead of opening everything again.
type Persistent interface {
	// SaveState serializes positions, cash and the tuned config.
	SaveState() (json.RawMessage, error)
	// RestoreState replaces the task's state with one from SaveState.
	RestoreState(raw json.RawMessage) error
	// EquityUSD marks the task's money to its last known prices: free
	// cash plus open positions plus anything earned and not in either.
	EquityUSD() float64
}

var (
	_ Persistent = (*Momentum)(nil)
	_ Persistent = (*LiquidityProvision)(nil)
	_ Persistent = (*LiquidationHunting)(nil)
	_ Persistent = (*CrossChainYield)(nil)
)

// executionCostRate is a 0.30% DEX fee plus 0.05% slippage, charged on
// the notional of every swap. Tasks trade frictionlessly; the ledger adds
// this. internal/sim charges the same rate.
const executionCostRate = 0.0035

// ExecutionCostUSD is what a paper trade would have cost to execute.
func ExecutionCostUSD(t Trade) float64 {
	switch t.TradeType {
	case "momentum_enter":
		return t.AmountIn * executionCostRate
	case "momentum_exit":
		// AmountIn is token units on an exit; the USD notional is what
		// came back.
		return t.AmountOut * executionCostRate
	case "lp_open", "lp_close":
		// Entering or leaving a two-sided position swaps about half of it.
		return t.AmountIn * executionCostRate / 2
	}
	return 0
}

type momentumState struct {
	Config      MomentumConfig    `json:"config"`
	FreeCapital float64           `json:"free_capital"`
	History     []priceSample     `json:"history,omitempty"`
	Position    *momentumPosition `json:"position,omitempty"`
	DailyDate   string            `json:"daily_date,omitempty"`
	DailyTotal  int               `json:"daily_total"`
	TotalTrades int               `json:"total_trades"`
	TotalWins   int               `json:"total_wins"`
}

func (m *Momentum) SaveState() (json.RawMessage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return json.Marshal(momentumState{
		Config: m.cfg, FreeCapital: m.freeCapital, History: m.history, Position: m.position,
		DailyDate: m.dailyDate, DailyTotal: m.dailyTotal, TotalTrades: m.totalTrades, TotalWins: m.totalWins,
	})
}

func (m *Momentum) RestoreState(raw json.RawMessage) error {
	var s momentumState
	if err := json.Unmarshal(raw, &s); err != nil {
		return fmt.Errorf("momentum: restore state: %w", err)
	}
	if err := s.Config.Validate(); err != nil {
		return fmt.Errorf("momentum: restore state: %w", err)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cfg, m.freeCapital, m.history, m.position = s.Config, s.FreeCapital, s.History, s.Position
	m.dailyDate, m.dailyTotal, m.totalTrades, m.totalWins = s.DailyDate, s.DailyTotal, s.TotalTrades, s.TotalWins
	return nil
}

func (m *Momentum) EquityUSD() float64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.position == nil {
		return m.freeCapital
	}
	price := m.latestPriceLocked()
	if price <= 0 {
		price = m.position.EntryPrice
	}
	return m.freeCapital + m.position.Units*price
}

type liquidityState struct {
	Config        LiquidityProvisionConfig `json:"config"`
	FreeCapital   float64                  `json:"free_capital"`
	Position      *lpPosition              `json:"position,omitempty"`
	LastPrice     float64                  `json:"last_price"`
	LastRebalance time.Time                `json:"last_rebalance"`
	LastAccrual   time.Time                `json:"last_accrual"`
}

func (l *LiquidityProvision) SaveState() (json.RawMessage, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return json.Marshal(liquidityState{
		Config: l.cfg, FreeCapital: l.freeCapital, Position: l.position,
		LastPrice: l.lastPrice, LastRebalance: l.lastRebalance, LastAccrual: l.lastAccrual,
	})
}

func (l *LiquidityProvision) RestoreState(raw json.RawMessage) error {
	var s liquidityState
	if err := json.Unmarshal(raw, &s); err != nil {
		return fmt.Errorf("liquidity_provision: restore state: %w", err)
	}
	if err := s.Config.Validate(); err != nil {
		return fmt.Errorf("liquidity_provision: restore state: %w", err)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.cfg, l.freeCapital, l.position = s.Config, s.FreeCapital, s.Position
	l.lastPrice, l.lastRebalance = s.LastPrice, s.LastRebalance
	// Fees are only counted while the agent can see the price: nobody
	// watched the range during the gap, so time asleep earns nothing.
	// Leaving lastAccrual zero makes the next tick start the clock.
	l.lastAccrual = time.Time{}
	return nil
}

func (l *LiquidityProvision) EquityUSD() float64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.position == nil {
		return l.freeCapital
	}
	il := ImpermanentLoss(l.position.EntryPrice, l.lastPrice)
	return l.freeCapital + l.position.ValueUSD*(1+il) + l.position.FeesEarned
}

type liquidationState struct {
	Config       LiquidationHuntingConfig `json:"config"`
	FreeCapital  float64                  `json:"free_capital"`
	EarnedUSD    float64                  `json:"earned_usd"`
	DailyDate    string                   `json:"daily_date,omitempty"`
	DailyCount   int                      `json:"daily_count"`
	TotalSuccess int                      `json:"total_success"`
	TotalAttempt int                      `json:"total_attempt"`
}

func (l *LiquidationHunting) SaveState() (json.RawMessage, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return json.Marshal(liquidationState{
		Config: l.cfg, FreeCapital: l.freeCapital, EarnedUSD: l.earnedUSD,
		DailyDate: l.dailyDate, DailyCount: l.dailyCount,
		TotalSuccess: l.totalSuccess, TotalAttempt: l.totalAttempt,
	})
}

func (l *LiquidationHunting) RestoreState(raw json.RawMessage) error {
	var s liquidationState
	if err := json.Unmarshal(raw, &s); err != nil {
		return fmt.Errorf("liquidation_hunting: restore state: %w", err)
	}
	if err := s.Config.Validate(); err != nil {
		return fmt.Errorf("liquidation_hunting: restore state: %w", err)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.cfg, l.freeCapital, l.earnedUSD = s.Config, s.FreeCapital, s.EarnedUSD
	l.dailyDate, l.dailyCount = s.DailyDate, s.DailyCount
	l.totalSuccess, l.totalAttempt = s.TotalSuccess, s.TotalAttempt
	return nil
}

func (l *LiquidationHunting) EquityUSD() float64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.freeCapital + l.earnedUSD
}

type yieldState struct {
	Config        CrossChainYieldConfig    `json:"config"`
	FreeCapital   float64                  `json:"free_capital"`
	Allocation    map[string]positionState `json:"allocation"`
	LastRebalance time.Time                `json:"last_rebalance"`
	LastAccrual   time.Time                `json:"last_accrual"`
}

func (c *CrossChainYield) SaveState() (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return json.Marshal(yieldState{
		Config: c.cfg, FreeCapital: c.freeCapital, Allocation: c.allocation,
		LastRebalance: c.lastRebalance, LastAccrual: c.lastAccrual,
	})
}

func (c *CrossChainYield) RestoreState(raw json.RawMessage) error {
	var s yieldState
	if err := json.Unmarshal(raw, &s); err != nil {
		return fmt.Errorf("cross_chain_yield: restore state: %w", err)
	}
	if err := s.Config.Validate(); err != nil {
		return fmt.Errorf("cross_chain_yield: restore state: %w", err)
	}
	if s.Allocation == nil {
		s.Allocation = map[string]positionState{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cfg, c.freeCapital, c.allocation = s.Config, s.FreeCapital, s.Allocation
	// Supplied USDC keeps earning while nobody watches, so the first tick
	// after a gap accrues the whole gap at the last known rate.
	c.lastRebalance, c.lastAccrual = s.LastRebalance, s.LastAccrual
	return nil
}

func (c *CrossChainYield) EquityUSD() float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.totalCapitalLocked()
}
