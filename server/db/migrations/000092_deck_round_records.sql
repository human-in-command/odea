-- A round of a deck left behind is kept as it was when the next one opened: its
-- title, its question, and for each live panel the version it had, its choices, its
-- recommended choice and its place. A trigger on decks records it, so that no way
-- of opening a round can forget to.
-- Rounds left before this migration have no record and are read as before.
-- Additive migration: single-transaction safe and idempotent.
-- To go back: DROP TRIGGER trg_decks_record_round ON decks;
-- DROP FUNCTION fn_decks_record_round(); DROP TABLE deck_rounds;

CREATE TABLE IF NOT EXISTS deck_rounds (
    deck_id     BIGINT NOT NULL REFERENCES decks (id) ON DELETE CASCADE,
    round       INTEGER NOT NULL CHECK (round >= 1),
    title       TEXT NOT NULL,
    question    TEXT,
    nature      TEXT NOT NULL,
    panels      JSONB NOT NULL,
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (deck_id, round)
);

-- Recorded before the change that opens the next round is written: what the reader
-- did to the answered round is part of it.
CREATE OR REPLACE FUNCTION fn_decks_record_round()
RETURNS TRIGGER AS $$
BEGIN
    INSERT INTO deck_rounds (deck_id, round, title, question, nature, panels)
    SELECT OLD.id, OLD.round, OLD.title, OLD.question, OLD.nature,
           COALESCE((
               SELECT jsonb_agg(jsonb_build_object(
                          'id', b.id, 'version', b.version, 'position', b.position,
                          'beside', b.beside, 'panel_id', b.panel_id,
                          'choices', b.choices, 'recommended', b.recommended
                      ) ORDER BY b.position, b.id)
               FROM blocks b
               WHERE b.deck_id = OLD.id AND b.archived_at IS NULL
           ), '[]'::jsonb)
    ON CONFLICT (deck_id, round) DO NOTHING;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_decks_record_round ON decks;
CREATE TRIGGER trg_decks_record_round
    AFTER UPDATE OF round ON decks
    FOR EACH ROW
    WHEN (NEW.round > OLD.round)
    EXECUTE FUNCTION fn_decks_record_round();
