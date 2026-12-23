-- Index the searched text of answered cards: question, written answer and
-- chosen options. The decision search computed it for every answered card at
-- query time, which alone could exceed the search time limit (#2095).
-- A chosen option that is not a whole number is ignored, so that no stored row
-- can fail the build. The build blocks writes to messages, not reads.
-- Additive migration: single-transaction safe, idempotent, no CONCURRENTLY.

CREATE OR REPLACE FUNCTION answered_card_search_text(
    content text, answer_text text, options jsonb, answer_options jsonb
) RETURNS text
LANGUAGE sql IMMUTABLE AS $f$
    SELECT concat_ws(' ', content, answer_text, (
        SELECT string_agg(options ->> CASE WHEN o.idx ~ '^-?[0-9]{1,9}$' THEN o.idx::int END, ' ')
        FROM jsonb_array_elements_text(
            CASE WHEN jsonb_typeof(answer_options) = 'array' THEN answer_options ELSE '[]'::jsonb END
        ) AS o(idx)))
$f$;

CREATE INDEX IF NOT EXISTS ix_messages_answered_card_search
    ON messages USING GIN (
        to_tsvector('agora_search', answered_card_search_text(content, answer_text, options, answer_options))
    )
    WHERE kind = 'request' AND answered_at IS NOT NULL AND withdrawn_at IS NULL
      AND deleted_at IS NULL AND archived_at IS NULL;

-- Statistics of the indexed expression, without waiting for autovacuum.
ANALYZE messages;
