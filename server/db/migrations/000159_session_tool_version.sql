-- The version of the tool a session started on (#2322).
-- Additive, idempotent, single transaction.

ALTER TABLE sessions
    ADD COLUMN IF NOT EXISTS tool_version TEXT,
    ADD COLUMN IF NOT EXISTS tool_version_major TEXT;
