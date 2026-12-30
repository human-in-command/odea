-- Requests to end a session launched by someone else (#1067): a session records
-- one, the owner answers. At most one is pending per target session. A trigger
-- withdraws it when the session ends, so that no way of ending a session can
-- forget to.
-- Additive migration: single-transaction safe and idempotent.
-- To go back: DROP TRIGGER trg_sessions_withdraw_termination_requests ON sessions;
-- DROP FUNCTION fn_sessions_withdraw_termination_requests();
-- DROP TABLE session_termination_requests;

CREATE TABLE IF NOT EXISTS session_termination_requests (
    id                   BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    owner_user_id        BIGINT NOT NULL REFERENCES users(id),
    target_session_id    BIGINT NOT NULL REFERENCES sessions(id),
    requester_session_id BIGINT NOT NULL REFERENCES sessions(id),
    reason               TEXT NOT NULL,
    content_key_id       TEXT
                         CHECK (content_key_id IS NULL OR length(btrim(content_key_id)) BETWEEN 1 AND 64),
    state                TEXT NOT NULL DEFAULT 'pending'
                         CHECK (state IN ('pending', 'approved', 'refused', 'withdrawn')),
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    closed_at            TIMESTAMPTZ,
    answered_by          BIGINT REFERENCES users(id),
    CHECK ((state = 'pending') = (closed_at IS NULL)),
    CHECK ((state IN ('approved', 'refused')) = (answered_by IS NOT NULL))
);

CREATE UNIQUE INDEX IF NOT EXISTS ux_session_termination_requests_pending
    ON session_termination_requests (target_session_id)
    WHERE state = 'pending';

CREATE INDEX IF NOT EXISTS ix_session_termination_requests_owner_pending
    ON session_termination_requests (owner_user_id, id)
    WHERE state = 'pending';

CREATE OR REPLACE FUNCTION fn_sessions_withdraw_termination_requests()
RETURNS TRIGGER AS $$
BEGIN
    UPDATE session_termination_requests
    SET state = 'withdrawn', closed_at = NEW.ended_at
    WHERE target_session_id = NEW.id AND state = 'pending';
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_sessions_withdraw_termination_requests ON sessions;
CREATE TRIGGER trg_sessions_withdraw_termination_requests
    AFTER UPDATE OF ended_at ON sessions
    FOR EACH ROW
    WHEN (OLD.ended_at IS NULL AND NEW.ended_at IS NOT NULL)
    EXECUTE FUNCTION fn_sessions_withdraw_termination_requests();
