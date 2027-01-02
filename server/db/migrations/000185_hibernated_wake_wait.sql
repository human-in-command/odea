-- Persists when a sleeping session's wake-up could not run for lack of usable credit
-- or seat level bounds (#3682), so the server retries automatically when credit returns
-- and keeps the single thread notice across restarts.
-- Additive, idempotent, single transaction. Existing rows stay untouched (NULL).

ALTER TABLE handoffs
    ADD COLUMN IF NOT EXISTS wake_wait_cause TEXT,
    ADD COLUMN IF NOT EXISTS wake_waiting_since TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS wake_thread_id BIGINT REFERENCES threads(id) ON DELETE SET NULL;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'handoffs_wake_wait_cause_check'
    ) THEN
        ALTER TABLE handoffs
            ADD CONSTRAINT handoffs_wake_wait_cause_check
            CHECK (wake_wait_cause IS NULL OR wake_wait_cause IN ('no_credit', 'seat_levels'));
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS ix_handoffs_hibernated_wake_wait
    ON handoffs (wake_waiting_since ASC, id ASC)
    WHERE state = 'hibernated' AND wake_wait_cause IS NOT NULL;
