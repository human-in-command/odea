-- A participant may be left asleep by the ordinary messages of a thread (#3514).
-- Every existing participant keeps being woken by every message.
-- Additive, idempotent, single transaction. No existing row is read or changed.

ALTER TABLE thread_participants
    ADD COLUMN IF NOT EXISTS woken_by_all BOOLEAN NOT NULL DEFAULT TRUE;

-- The setting of a session that ended, kept for the one that replaces it.
ALTER TABLE thread_receipts
    ADD COLUMN IF NOT EXISTS left_quiet BOOLEAN NOT NULL DEFAULT FALSE;

CREATE INDEX IF NOT EXISTS ix_thread_participants_quiet
    ON thread_participants (agent_id, thread_id)
    WHERE NOT woken_by_all;
