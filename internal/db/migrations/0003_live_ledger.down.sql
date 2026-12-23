DROP TABLE IF EXISTS llm_spend;
ALTER TABLE agents
    DROP COLUMN IF EXISTS task_state,
    DROP COLUMN IF EXISTS equity_usd,
    DROP COLUMN IF EXISTS settled_equity_usd,
    DROP COLUMN IF EXISTS settled_at;
