-- A deck says what it asks (one line), and a panel can recommend one of its choices.
-- Both columns are nullable: every deck and panel delivered before keeps NULL.
-- Additive migration: single-transaction safe and idempotent.

ALTER TABLE decks
    ADD COLUMN IF NOT EXISTS question TEXT;

ALTER TABLE decks
    DROP CONSTRAINT IF EXISTS decks_question_length_check;

ALTER TABLE decks
    ADD CONSTRAINT decks_question_length_check
    CHECK (question IS NULL OR char_length(question) BETWEEN 1 AND 120);

ALTER TABLE blocks
    ADD COLUMN IF NOT EXISTS recommended SMALLINT;

ALTER TABLE blocks
    DROP CONSTRAINT IF EXISTS blocks_recommended_check;

ALTER TABLE blocks
    ADD CONSTRAINT blocks_recommended_check
    CHECK (recommended IS NULL OR recommended >= 1);
