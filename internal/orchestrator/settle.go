//go:build !js

package orchestrator

import (
	"context"
	"fmt"
	"time"
)

var _ EpochSettler = (*PostgresEpochStore)(nil)

// openBook is one agent's unsettled stretch.
type openBook struct {
	id              string
	settledAt       time.Time
	equity, settled float64
	fees, llm       float64
}

// settle computes the ledger for one stretch. Trade fees are charged here
// because tasks trade without them; bridge fees are excluded upstream, as
// the yield task already pays those from its cash.
func (b openBook) settle(epochID string, now time.Time) Ledger {
	days := now.Sub(b.settledAt).Hours() / 24
	if days < 0 {
		days = 0
	}
	l := Ledger{
		AgentID: b.id, EpochID: epochID,
		RealizedTradingPnL: b.equity - b.settled,
		TradingFees:        b.fees,
		LLMCost:            b.llm,
		InfraRent:          RentPerDayUSD * days,
	}
	l.RealizedNetProfit = l.RealizedTradingPnL - l.TradingFees - l.LLMCost - l.InfraRent
	return l
}

// SettleEpoch turns each living agent's change in equity since its last
// settlement into a ledger row and rolls it into balance, lifetime P&L,
// trade count and losing streak. Agents without a ledger yet (never run)
// are skipped. Each agent settles in its own transaction, so a crash
// halfway leaves every book either closed once or still open.
func (s *PostgresEpochStore) SettleEpoch(ctx context.Context, epochID string, now time.Time) ([]Ledger, error) {
	const openQ = `
        SELECT a.id, a.settled_at, a.equity_usd, a.settled_equity_usd,
               COALESCE((SELECT SUM(t.fee_paid) FROM trades t
                         WHERE t.agent_id = a.id AND t.trade_type <> 'bridge'
                           AND t.executed_at > a.settled_at AND t.executed_at <= $1), 0),
               COALESCE((SELECT SUM(d.cost_usd) FROM strategist_decisions d
                         WHERE d.agent_id = a.id
                           AND d.decided_at > a.settled_at AND d.decided_at <= $1), 0)
        FROM agents a
        WHERE a.status IN ('active', 'paused')
          AND a.name NOT LIKE 'root\_treasury\_%'
          AND a.settled_at IS NOT NULL AND a.settled_at < $1
        ORDER BY a.created_at
    `
	rows, err := s.pool.Query(ctx, openQ, now)
	if err != nil {
		return nil, fmt.Errorf("orchestrator: settle: %w", err)
	}
	var books []openBook
	for rows.Next() {
		var b openBook
		if err := rows.Scan(&b.id, &b.settledAt, &b.equity, &b.settled, &b.fees, &b.llm); err != nil {
			rows.Close()
			return nil, fmt.Errorf("orchestrator: settle: %w", err)
		}
		books = append(books, b)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("orchestrator: settle: %w", err)
	}

	var out []Ledger
	for _, b := range books {
		l := b.settle(epochID, now)
		if err := s.closeBook(ctx, b, l, now); err != nil {
			return out, err
		}
		out = append(out, l)
	}
	return out, nil
}

func (s *PostgresEpochStore) closeBook(ctx context.Context, b openBook, l Ledger, now time.Time) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("orchestrator: settle %s: %w", b.id, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// The settled_at guard makes a second settlement of the same stretch
	// a no-op, whoever runs it.
	const updateQ = `
        UPDATE agents SET
            settled_equity_usd = $2,
            settled_at = $3,
            current_balance = current_balance + $4,
            peak_balance = GREATEST(peak_balance, current_balance + $4),
            total_pnl = total_pnl + $4,
            total_trades = (SELECT COUNT(*) FROM trades WHERE agent_id = $1 AND executed_at <= $3),
            consecutive_negative_epochs = CASE WHEN $4 > 0 THEN 0 ELSE consecutive_negative_epochs + 1 END
        WHERE id = $1 AND settled_at = $5
    `
	tag, err := tx.Exec(ctx, updateQ, b.id, b.equity, now, l.RealizedNetProfit, b.settledAt)
	if err != nil {
		return fmt.Errorf("orchestrator: settle %s: %w", b.id, err)
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	const ledgerQ = `
        INSERT INTO agent_ledgers (
            agent_id, epoch_id, realized_trading_pnl_usd, trading_fees_usd,
            llm_cost_usd, infra_rent_usd, realized_net_profit_usd
        ) VALUES ($1, $2, $3, $4, $5, $6, $7)
    `
	if _, err := tx.Exec(ctx, ledgerQ, l.AgentID, l.EpochID,
		l.RealizedTradingPnL, l.TradingFees, l.LLMCost, l.InfraRent, l.RealizedNetProfit); err != nil {
		return fmt.Errorf("orchestrator: settle %s: ledger: %w", b.id, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("orchestrator: settle %s: %w", b.id, err)
	}
	return nil
}
