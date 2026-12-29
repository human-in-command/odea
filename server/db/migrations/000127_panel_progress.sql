-- A panel can be announced before it is written, and name the session writing it.
-- Nullable and left NULL: every panel delivered before reads as written.
-- Additive migration: single-transaction safe and idempotent.

ALTER TABLE blocks
    ADD COLUMN IF NOT EXISTS writer_session BIGINT REFERENCES sessions(id);

ALTER TABLE blocks
    ADD COLUMN IF NOT EXISTS writing_since TIMESTAMPTZ;

ALTER TABLE blocks
    ADD COLUMN IF NOT EXISTS announced_at TIMESTAMPTZ;
