-- Owner-facing alerts for exhausted automatic launches, handoffs, and wake-ups (#3703).
-- Additive, idempotent, single transaction. No existing row is read or changed.

CREATE TABLE IF NOT EXISTS launch_refusals (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    owner_user_id  BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind           TEXT NOT NULL,
    machine_id     BIGINT NOT NULL REFERENCES machines(id) ON DELETE CASCADE,
    session_id     BIGINT REFERENCES sessions(id) ON DELETE SET NULL,
    handoff_id     BIGINT REFERENCES handoffs(id) ON DELETE SET NULL,
    action_id      BIGINT REFERENCES actions(id) ON DELETE SET NULL,
    thread_id      BIGINT REFERENCES threads(id) ON DELETE SET NULL,
    repo           TEXT NOT NULL DEFAULT '',
    reason_code    TEXT NOT NULL DEFAULT '',
    reason         TEXT NOT NULL DEFAULT '',
    tried_tools    TEXT[] NOT NULL DEFAULT '{}',
    content_key_id TEXT,
    occurred_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    seen_at        TIMESTAMPTZ,
    CONSTRAINT chk_launch_refusals_kind CHECK (kind IN ('hibernate_wake', 'auto_handoff', 'auto_launch'))
);

CREATE INDEX IF NOT EXISTS ix_launch_refusals_owner_unseen
    ON launch_refusals (owner_user_id, occurred_at DESC, id DESC)
    WHERE seen_at IS NULL;

CREATE INDEX IF NOT EXISTS ix_launch_refusals_handoff_unseen
    ON launch_refusals (handoff_id)
    WHERE seen_at IS NULL AND handoff_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS ix_launch_refusals_session_unseen
    ON launch_refusals (session_id)
    WHERE seen_at IS NULL AND session_id IS NOT NULL;
