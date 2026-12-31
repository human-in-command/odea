ALTER TABLE secrets ALTER COLUMN message_id SET NOT NULL;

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
