-- Closed cause of an abandoned handoff, read by the For You system cards (#2765).
-- Additive migration: single-transaction safe, idempotent. A row abandoned
-- before this migration keeps NULL and reads as 'other'; `reason` is unchanged.

ALTER TABLE handoffs ADD COLUMN IF NOT EXISTS abandon_cause TEXT;

DO $$
BEGIN
    ALTER TABLE handoffs ADD CONSTRAINT handoffs_abandon_cause_check
        CHECK (abandon_cause IS NULL OR abandon_cause IN (
            'note_expired',
            'launch_refused',
            'launch_failed',
            'successor_not_declared',
            'session_ended',
            'sleep_cancelled',
            'other'
        ));
EXCEPTION
    WHEN duplicate_object THEN NULL;
END $$;
