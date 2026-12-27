-- Per-quota level model choices (#2740): a choice for one independent quota of a
-- provider wins over the provider-wide row of user_level_model_choices, which is
-- left unchanged so that the previous server version keeps writing it.
-- model_id NULL means "Odea's default" (it hides the provider-wide choice),
-- '' means "no model at this level", an id chooses that model.
-- Additive migration: single-transaction safe, idempotent, no CONCURRENTLY.

CREATE TABLE IF NOT EXISTS user_quota_level_model_choices (
    owner_user_id BIGINT NOT NULL,
    tool TEXT NOT NULL,
    provider TEXT NOT NULL,
    quota_key TEXT NOT NULL CHECK (quota_key <> '' AND quota_key = lower(btrim(quota_key)) AND length(quota_key) <= 40),
    level_rank INT NOT NULL CHECK (level_rank IN (10, 20, 30, 40, 50)),
    model_id TEXT,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (owner_user_id, tool, provider, quota_key, level_rank)
);
