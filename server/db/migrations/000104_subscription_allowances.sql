-- Subscription allowances: plan, credit, or slots with payer (free/paid), quota_key, and measure origin (#2329).
-- Additive migration: single-transaction safe, idempotent.

CREATE TABLE IF NOT EXISTS tool_account_allowances (
    id               BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tool_account_id  BIGINT NOT NULL REFERENCES tool_accounts(id) ON DELETE CASCADE,
    quota_key        TEXT NOT NULL DEFAULT '' CHECK (length(quota_key) <= 40 AND quota_key = lower(btrim(quota_key))),
    kind             TEXT NOT NULL CHECK (kind IN ('plan', 'credit', 'slots')),
    payer            TEXT NOT NULL CHECK (payer IN ('free', 'paid')),
    measure_origin   TEXT NOT NULL CHECK (measure_origin IN ('read', 'computed', 'declared')),
    remaining_amount DOUBLE PRECISION,
    currency         TEXT CHECK (currency IS NULL OR length(currency) BETWEEN 1 AND 16),
    expires_at       TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_tool_account_allowances_account_quota UNIQUE (tool_account_id, quota_key)
);
