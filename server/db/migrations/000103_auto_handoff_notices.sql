-- Persist active pre-compaction in-turn auto-handoff notices per session (#2412).
-- Additive migration: single-transaction safe, idempotent.

CREATE TABLE IF NOT EXISTS auto_handoff_notices (
    session_id          BIGINT PRIMARY KEY REFERENCES sessions(id) ON DELETE CASCADE,
    owner_user_id       BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    effective_threshold INTEGER NOT NULL CHECK (effective_threshold > 0),
    context_used        INTEGER NOT NULL CHECK (context_used >= 0),
    noticed_at          TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS ix_auto_handoff_notices_owner
    ON auto_handoff_notices (owner_user_id, noticed_at ASC);
