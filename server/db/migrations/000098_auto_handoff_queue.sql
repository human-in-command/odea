-- Persist the FIFO arrival-order queue for sessions waiting on their
-- owner's automatic handoff pace across server restarts (#2344).
-- Additive migration: single-transaction safe, idempotent.

CREATE TABLE IF NOT EXISTS auto_handoff_queue (
    session_id    BIGINT PRIMARY KEY REFERENCES sessions(id) ON DELETE CASCADE,
    owner_user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    queued_at     TIMESTAMPTZ NOT NULL,
    seq           BIGINT GENERATED ALWAYS AS IDENTITY
);

CREATE INDEX IF NOT EXISTS ix_auto_handoff_queue_owner_fifo
    ON auto_handoff_queue (owner_user_id, queued_at ASC, seq ASC);

CREATE INDEX IF NOT EXISTS ix_handoffs_auto_owner
    ON handoffs (owner_user_id, requested_at DESC)
    WHERE trigger_kind = 'auto';
