-- Keyed search_marks on deck titles, so an encrypted title stays searchable
-- (#3422). Existing encrypted titles get theirs from the background task.
-- Additive, idempotent, single-transaction safe.

ALTER TABLE decks
    ADD COLUMN IF NOT EXISTS search_marks BIGINT[];

CREATE INDEX IF NOT EXISTS ix_decks_search_marks
    ON decks USING GIN (search_marks)
    WHERE search_marks IS NOT NULL;
