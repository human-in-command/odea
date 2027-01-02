-- The figures of a structure read the requests of a session once they are answered too (#2608).
-- Additive, idempotent, single transaction. No existing row is read or changed.

CREATE INDEX IF NOT EXISTS ix_request_statuses_session
    ON request_statuses (agent_id, session_id)
    WHERE session_id IS NOT NULL;
