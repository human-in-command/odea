-- Optional prompt cache lifetime choice per subscription and per launched session.
-- Nullable and left NULL: existing subscriptions and sessions stay on tool default.
-- Additive migration: single-transaction safe and idempotent.

ALTER TABLE tool_accounts
    ADD COLUMN IF NOT EXISTS prompt_cache_ttl TEXT;

ALTER TABLE tool_accounts
    DROP CONSTRAINT IF EXISTS tool_accounts_prompt_cache_ttl_check;

ALTER TABLE tool_accounts
    ADD CONSTRAINT tool_accounts_prompt_cache_ttl_check
    CHECK (prompt_cache_ttl IS NULL OR prompt_cache_ttl IN ('5m', '1h'));

ALTER TABLE sessions
    ADD COLUMN IF NOT EXISTS prompt_cache_ttl TEXT;

ALTER TABLE sessions
    DROP CONSTRAINT IF EXISTS sessions_prompt_cache_ttl_check;

ALTER TABLE sessions
    ADD CONSTRAINT sessions_prompt_cache_ttl_check
    CHECK (prompt_cache_ttl IS NULL OR prompt_cache_ttl IN ('5m', '1h'));
