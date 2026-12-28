-- Only a background task runs behind a session (#2856).
-- Additive migration: single-transaction safe, idempotent. A presence written
-- before this migration reads false until the connector reports again.

ALTER TABLE ephemeral_session_presence
    ADD COLUMN IF NOT EXISTS activity_background BOOLEAN NOT NULL DEFAULT FALSE;
