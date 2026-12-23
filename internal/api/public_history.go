package api

import (
	"context"
	"fmt"
	"time"
)

var _ publicHistoryStore = (*PostgresStore)(nil)

// PublicHistory reads the epoch schedule, the family tree and recent
// trades for the public feed. It selects only what the site shows.
func (s *PostgresStore) PublicHistory(ctx context.Context) (PublicHistory, error) {
	var h PublicHistory
	var anchor *time.Time
	const headQ = `
        SELECT COALESCE((SELECT MAX(started_at) FROM epochs), (SELECT MIN(settled_at) FROM agents)),
               COALESCE((SELECT usd FROM llm_spend WHERE month = date_trunc('month', now() AT TIME ZONE 'UTC')::date), 0)
    `
	if err := s.pool.QueryRow(ctx, headQ).Scan(&anchor, &h.MonthSpendUSD); err != nil {
		return h, fmt.Errorf("api: public schedule: %w", err)
	}
	if anchor != nil {
		h.ScheduleAnchor = *anchor
	}

	const epochsQ = `
        SELECT epoch_number, started_at, total_agents, agents_spawned, agents_killed, total_pnl
        FROM (SELECT * FROM epochs ORDER BY epoch_number DESC LIMIT 90) e
        ORDER BY epoch_number
    `
	rows, err := s.pool.Query(ctx, epochsQ)
	if err != nil {
		return h, fmt.Errorf("api: public epochs: %w", err)
	}
	for rows.Next() {
		var e PublicEpoch
		if err := rows.Scan(&e.Number, &e.At, &e.Alive, &e.Born, &e.Died, &e.NetUSD); err != nil {
			rows.Close()
			return h, fmt.Errorf("api: public epochs: %w", err)
		}
		h.Epochs = append(h.Epochs, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return h, fmt.Errorf("api: public epochs: %w", err)
	}

	const treeQ = `
        SELECT a.id, COALESCE(a.parent_id::text, ''), COALESCE(l.second_parent_id::text, ''),
               a.name, a.task_type, a.chain, a.node_class, a.status, a.generation, a.total_pnl,
               a.created_at, a.killed_at,
               CASE WHEN a.status = 'dead' THEN COALESCE(a.kill_reason, '') ELSE '' END
        FROM agents a LEFT JOIN lineage l ON l.child_id = a.id
        WHERE a.name NOT LIKE 'root\_treasury\_%'
        ORDER BY a.created_at DESC LIMIT 200
    `
	rows, err = s.pool.Query(ctx, treeQ)
	if err != nil {
		return h, fmt.Errorf("api: public tree: %w", err)
	}
	for rows.Next() {
		var n PublicTreeNode
		if err := rows.Scan(&n.ID, &n.ParentID, &n.SecondParentID, &n.Name, &n.TaskType, &n.Chain,
			&n.NodeClass, &n.Status, &n.Generation, &n.NetPnLUSD, &n.BornAt, &n.DiedAt, &n.Cause); err != nil {
			rows.Close()
			return h, fmt.Errorf("api: public tree: %w", err)
		}
		h.Tree = append(h.Tree, n)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return h, fmt.Errorf("api: public tree: %w", err)
	}

	// amount_usd is the dollar side: an exit reports token units going in.
	const tradesQ = `
        SELECT a.name, a.task_type, t.chain, t.trade_type, t.dex, t.token_pair,
               CASE WHEN t.trade_type = 'momentum_exit' THEN t.amount_out ELSE t.amount_in END,
               COALESCE(t.pnl, 0), t.executed_at
        FROM trades t JOIN agents a ON a.id = t.agent_id
        ORDER BY t.executed_at DESC LIMIT 20
    `
	rows, err = s.pool.Query(ctx, tradesQ)
	if err != nil {
		return h, fmt.Errorf("api: public trades: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var t PublicTrade
		if err := rows.Scan(&t.AgentName, &t.TaskType, &t.Chain, &t.Kind, &t.Venue, &t.Pair,
			&t.AmountUSD, &t.PnLUSD, &t.At); err != nil {
			return h, fmt.Errorf("api: public trades: %w", err)
		}
		h.Trades = append(h.Trades, t)
	}
	return h, rows.Err()
}
