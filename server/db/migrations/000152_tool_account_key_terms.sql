-- What the owner states about an API key (#3389): what happens to unused credit and what
-- happens at zero. NULL: not said, so nothing changes for the keys that exist.
-- Additive migration: single-transaction safe, idempotent, no CONCURRENTLY.

ALTER TABLE tool_accounts
    ADD COLUMN IF NOT EXISTS unused_credit TEXT,
    ADD COLUMN IF NOT EXISTS at_zero TEXT;

ALTER TABLE tool_accounts
    DROP CONSTRAINT IF EXISTS tool_accounts_unused_credit_check,
    DROP CONSTRAINT IF EXISTS tool_accounts_at_zero_check;

ALTER TABLE tool_accounts
    ADD CONSTRAINT tool_accounts_unused_credit_check CHECK (unused_credit IN ('lost', 'kept')),
    ADD CONSTRAINT tool_accounts_at_zero_check CHECK (at_zero IN ('stops', 'bills'));
