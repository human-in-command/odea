-- The choices the reader sets on a version the deck has left, one per reader and
-- panel. The record of that version (deck_rounds) is never rewritten.
-- Additive migration: single-transaction safe and idempotent.
-- To go back: DROP TABLE deck_round_answers;

CREATE TABLE IF NOT EXISTS deck_round_answers (
    deck_id  BIGINT NOT NULL REFERENCES decks (id) ON DELETE CASCADE,
    round    INTEGER NOT NULL CHECK (round >= 1),
    block_id BIGINT NOT NULL REFERENCES blocks (id) ON DELETE CASCADE,
    by_agent BIGINT NOT NULL REFERENCES agents (id),
    status   TEXT,
    at       TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (deck_id, round, block_id, by_agent)
);
