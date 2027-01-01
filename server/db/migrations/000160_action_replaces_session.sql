-- A launch may replace a paused session (#2749): that session is then no longer relaunched.
-- Older actions replace nothing. Additive, idempotent, single-transaction safe.

ALTER TABLE actions ADD COLUMN IF NOT EXISTS replaces_session_id BIGINT REFERENCES sessions(id);

CREATE INDEX IF NOT EXISTS ix_actions_replaces_session
    ON actions (replaces_session_id)
    WHERE replaces_session_id IS NOT NULL;
