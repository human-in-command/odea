-- The newer-model offers an owner turned down (#1742): that model, at that level of
-- that (tool, provider), is not offered again. A later version is.
-- Additive migration: single-transaction safe and idempotent.

CREATE TABLE IF NOT EXISTS user_hidden_newer_models (
    owner_user_id BIGINT NOT NULL,
    tool TEXT NOT NULL,
    provider TEXT NOT NULL,
    level_rank INT NOT NULL CHECK (level_rank IN (10, 20, 30, 40)),
    model_id TEXT NOT NULL,
    hidden_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (owner_user_id, tool, provider, level_rank, model_id)
);
