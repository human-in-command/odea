-- Who answered a deck: the last round each reader answered and when (#2815).
-- Additive migration: single-transaction safe, idempotent. A reading written
-- before this migration keeps NULL: who answered was not recorded.

ALTER TABLE deck_reads ADD COLUMN IF NOT EXISTS answered_round INTEGER;
ALTER TABLE deck_reads ADD COLUMN IF NOT EXISTS answered_at TIMESTAMPTZ;

DO $$
BEGIN
    ALTER TABLE deck_reads ADD CONSTRAINT deck_reads_answered_round_check
        CHECK (answered_round IS NULL OR answered_round > 0);
EXCEPTION
    WHEN duplicate_object THEN NULL;
END $$;
