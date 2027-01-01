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

-- The two facts can also be asked for on a card (#3383).
ALTER TABLE credential_entrustments
    DROP CONSTRAINT IF EXISTS credential_entrustments_change_check;

ALTER TABLE credential_entrustments
    ADD CONSTRAINT credential_entrustments_change_check
    CHECK (change IN ('entrust_key', 'mode', 'preferred_tool', 'prompt_cache_ttl', 'credit_per_month_usd', 'credit_renews_on'));
