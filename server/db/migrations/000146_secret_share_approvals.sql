-- A secret for another owner's agent, or for one acting for a team, waits for
-- the sender's owner (#1830). Until the owner accepts, the secret has no thread
-- message and no recipient row: nothing the recipient reads can name it.
-- Additive migration: single-transaction safe and idempotent.
-- To go back: DELETE FROM secrets WHERE message_id IS NULL;
-- DROP TABLE secret_share_approvals;
-- ALTER TABLE secrets ALTER COLUMN message_id SET NOT NULL;

ALTER TABLE secrets ALTER COLUMN message_id DROP NOT NULL;

CREATE TABLE IF NOT EXISTS secret_share_approvals (
    secret_id            BIGINT PRIMARY KEY REFERENCES secrets(id) ON DELETE CASCADE,
    owner_user_id        BIGINT NOT NULL REFERENCES users(id),
    sender_session_id    BIGINT NOT NULL REFERENCES sessions(id),
    recipient_session_id BIGINT NOT NULL REFERENCES sessions(id),
    state                TEXT NOT NULL DEFAULT 'pending'
                         CHECK (state IN ('pending', 'approved', 'refused', 'expired', 'withdrawn')),
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    closed_at            TIMESTAMPTZ,
    answered_by          BIGINT REFERENCES users(id),
    CHECK ((state = 'pending') = (closed_at IS NULL)),
    CHECK ((state IN ('approved', 'refused')) = (answered_by IS NOT NULL))
);

CREATE INDEX IF NOT EXISTS ix_secret_share_approvals_owner_pending
    ON secret_share_approvals (owner_user_id, secret_id)
    WHERE state = 'pending';
