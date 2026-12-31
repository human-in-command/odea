-- 000141_deck_favorites.sql — review decks: the human marks one favorite panel per section.
--
-- One row per section of a deck. section_id is the block id of the section title, 0 for
-- the panels above the first section. block_id is NULL once the human removed the mark:
-- the row keeps the date, so that the next send tells it. The primary key holds "one
-- favorite per section" whatever the number of windows writing at once.
-- Additive migration: single-transaction safe and idempotent.
-- To go back: DROP TABLE deck_favorites;

CREATE TABLE IF NOT EXISTS deck_favorites (
    deck_id    BIGINT NOT NULL REFERENCES decks (id) ON DELETE CASCADE,
    section_id BIGINT NOT NULL CHECK (section_id >= 0),
    block_id   BIGINT REFERENCES blocks (id) ON DELETE CASCADE,
    by_agent   BIGINT NOT NULL REFERENCES agents (id),
    marked_at  TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (deck_id, section_id),
    UNIQUE (block_id)
);
