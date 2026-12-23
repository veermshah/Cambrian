-- Live ledger: what the swarm needs to survive restarts.
--
-- Free hosts put the process to sleep several times a day. Before this
-- migration an agent's open positions lived only in memory, so each boot
-- opened new ones, and nothing ever rolled trades into total_pnl or
-- current_balance. No agent could earn, breed or die.
--
--   task_state          the task's positions, cash and tuned config
--   equity_usd          the task's own mark of its money, last saved
--   settled_equity_usd  equity at the last epoch settlement
--   settled_at          when that settlement happened; NULL = no ledger yet
ALTER TABLE agents
    ADD COLUMN task_state JSONB,
    ADD COLUMN equity_usd NUMERIC(20, 9),
    ADD COLUMN settled_equity_usd NUMERIC(20, 9),
    ADD COLUMN settled_at TIMESTAMPTZ;

-- Month-to-date LLM spend, so LLM_SPEND_CAP_USD holds across restarts.
CREATE TABLE llm_spend (
    month DATE PRIMARY KEY,
    usd NUMERIC(12, 6) NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
