-- What the owner states about an API key whose unused credit is lost (#3498): the amount
-- granted each month and the date of its next renewal. NULL: not said, so nothing changes.
-- Additive migration: single-transaction safe, idempotent, no CONCURRENTLY.

ALTER TABLE tool_accounts
    ADD COLUMN IF NOT EXISTS credit_per_month_usd DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS credit_renews_on DATE;

ALTER TABLE tool_accounts
    DROP CONSTRAINT IF EXISTS tool_accounts_credit_per_month_usd_check;

ALTER TABLE tool_accounts
    ADD CONSTRAINT tool_accounts_credit_per_month_usd_check
    CHECK (credit_per_month_usd > 0 AND credit_per_month_usd < 'Infinity');
