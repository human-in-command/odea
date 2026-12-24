-- A round of a deck, once answered or left behind, is kept as it was: its title,
-- its question, and for each live panel the version it had, its choices, its
-- recommended choice and its place. A trigger on decks records it, so that no way
-- of closing a round can forget to.
-- Rounds closed before this migration have no record and are read as before.
-- Additive migration: single-transaction safe and idempotent.
-- To go back: DROP TRIGGER trg_decks_record_round ON decks;
-- DROP FUNCTION fn_decks_record_round(), fn_record_deck_round(decks, boolean);
-- DROP TABLE deck_rounds;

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

CREATE OR REPLACE FUNCTION fn_record_deck_round(dk decks, overwrite BOOLEAN)
RETURNS VOID AS $$
    INSERT INTO deck_rounds (deck_id, round, title, question, nature, panels)
    SELECT dk.id, dk.round, dk.title, dk.question, dk.nature,
           COALESCE((
               SELECT jsonb_agg(jsonb_build_object(
                          'id', b.id, 'version', b.version, 'position', b.position,
                          'beside', b.beside, 'panel_id', b.panel_id,
                          'choices', b.choices, 'recommended', b.recommended
                      ) ORDER BY b.position, b.id)
               FROM blocks b
               WHERE b.deck_id = dk.id AND b.archived_at IS NULL
           ), '[]'::jsonb)
    ON CONFLICT (deck_id, round) DO UPDATE
    SET title = EXCLUDED.title, question = EXCLUDED.question, nature = EXCLUDED.nature,
        panels = EXCLUDED.panels || COALESCE((
            SELECT jsonb_agg(kept.panel)
            FROM jsonb_array_elements(deck_rounds.panels) AS kept (panel)
            WHERE NOT EXISTS (
                SELECT 1 FROM jsonb_array_elements(EXCLUDED.panels) AS live (panel)
                WHERE live.panel -> 'id' = kept.panel -> 'id'
            )
        ), '[]'::jsonb),
        recorded_at = now()
    WHERE overwrite;
$$ LANGUAGE sql;

-- An answered round is recorded as answered, and recorded again only if it is
-- delivered and answered anew: a panel archived in between stays recorded. A round left behind without a record is recorded as
-- it stands, before the change that opens the next one is written.
CREATE OR REPLACE FUNCTION fn_decks_record_round()
RETURNS TRIGGER AS $$
BEGIN
    IF NEW.round > OLD.round THEN
        PERFORM fn_record_deck_round(OLD, FALSE);
    ELSIF NEW.state = 'reviewed' AND OLD.state <> 'reviewed' THEN
        PERFORM fn_record_deck_round(NEW, TRUE);
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_decks_record_round ON decks;
CREATE TRIGGER trg_decks_record_round
    AFTER UPDATE OF state, round ON decks
    FOR EACH ROW
    EXECUTE FUNCTION fn_decks_record_round();
