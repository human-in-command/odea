-- Subscription allowances: plan, credit, or slots with payer (free/paid) and measure origin (#2329).
-- Additive migration: single-transaction safe, idempotent.

CREATE TABLE IF NOT EXISTS tool_account_allowances (
    id               BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tool_account_id  BIGINT NOT NULL REFERENCES tool_accounts(id) ON DELETE CASCADE,
    kind             TEXT NOT NULL CHECK (kind IN ('plan', 'credit', 'slots')),
    payer            TEXT NOT NULL CHECK (payer IN ('free', 'paid')),
    measure_origin   TEXT NOT NULL CHECK (measure_origin IN ('read', 'computed', 'declared')),
    used_share       DOUBLE PRECISION,
    used_unit        TEXT CHECK (used_unit IS NULL OR used_unit IN ('percent', 'requests', 'tokens')),
    renews_at        TIMESTAMPTZ,
    remaining_amount DOUBLE PRECISION,
    currency         TEXT CHECK (currency IS NULL OR length(currency) BETWEEN 1 AND 16),
    expires_at       TIMESTAMPTZ,
    available_slots  INTEGER CHECK (available_slots IS NULL OR available_slots >= 0),
    max_slots        INTEGER CHECK (max_slots IS NULL OR max_slots > 0),
    measured_at      TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS ix_tool_account_allowances_account
    ON tool_account_allowances (tool_account_id, id);
