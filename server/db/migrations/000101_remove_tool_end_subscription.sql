-- Issue #2328: distinguish a removed tool from an absent one on a machine,
-- and mark ended subscriptions with an end timestamp and actor instead of
-- deleting them so sessions, quotas, and usage history stay readable.
-- Additive migration: single-transaction safe and idempotent.

ALTER TABLE inventory_choices
    DROP CONSTRAINT IF EXISTS inventory_choices_state_check;

ALTER TABLE inventory_choices
    ADD CONSTRAINT inventory_choices_state_check
    CHECK (
        state IN ('confirmed', 'excluded')
        OR (kind = 'repository' AND state = 'detected')
        OR (kind = 'tool' AND state IN ('detected', 'removed'))
    );

ALTER TABLE tool_accounts
    ADD COLUMN IF NOT EXISTS ended_at TIMESTAMPTZ NULL,
    ADD COLUMN IF NOT EXISTS ended_by TEXT NULL;

ALTER TABLE tool_accounts
    DROP CONSTRAINT IF EXISTS tool_accounts_ended_by_len_check;

ALTER TABLE tool_accounts
    ADD CONSTRAINT tool_accounts_ended_by_len_check
    CHECK (ended_by IS NULL OR length(ended_by) BETWEEN 1 AND 100);

ALTER TABLE tool_accounts
    DROP CONSTRAINT IF EXISTS tool_accounts_ended_pair_check;

ALTER TABLE tool_accounts
    ADD CONSTRAINT tool_accounts_ended_pair_check
    CHECK ((ended_at IS NULL) = (ended_by IS NULL));

CREATE INDEX IF NOT EXISTS ix_tool_accounts_owner_active
    ON tool_accounts (owner_user_id)
    WHERE ended_at IS NULL;
