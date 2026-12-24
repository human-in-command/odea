-- The last round of a deck the human answered, so that an answer and a filing are told
-- apart. NULL: no answer left. A deck answered before this migration is one that reads
-- as sent today: reviewed, and filed by nobody.
-- Additive migration: single-transaction safe and idempotent.
-- To go back: ALTER TABLE decks DROP COLUMN answered_round;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = current_schema() AND table_name = 'decks' AND column_name = 'answered_round'
    ) THEN
        ALTER TABLE decks ADD COLUMN answered_round INTEGER;
        UPDATE decks d SET answered_round = d.round
        WHERE d.state = 'reviewed'
          AND NOT EXISTS (SELECT 1 FROM deck_reads r WHERE r.deck_id = d.id AND r.filed_at IS NOT NULL);
    END IF;
END $$;
