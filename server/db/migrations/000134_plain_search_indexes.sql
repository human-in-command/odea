-- Restrict full-text GIN indexes to plain rows (content_key_id IS NULL) so
-- encrypted ciphertext is not indexed (#3156). Encrypted rows are searched
-- through keyed search_marks instead.
-- Writes to messages, threads and blocks are blocked for the whole migration;
-- reads are blocked only from the DROP INDEX statements to commit.
-- Additive migration: single-transaction safe and idempotent.

CREATE INDEX IF NOT EXISTS ix_messages_search_vector_plain
    ON messages USING GIN (search_vector)
    WHERE content_key_id IS NULL;

CREATE INDEX IF NOT EXISTS ix_threads_search_vector_plain
    ON threads USING GIN (search_vector)
    WHERE content_key_id IS NULL;

CREATE INDEX IF NOT EXISTS ix_blocks_search_vector_plain
    ON blocks USING GIN (search_vector)
    WHERE content_key_id IS NULL;

CREATE INDEX IF NOT EXISTS ix_messages_answered_card_search_plain
    ON messages USING GIN (
        to_tsvector('agora_search', answered_card_search_text(content, answer_text, options, answer_options))
    )
    WHERE kind = 'request' AND answered_at IS NOT NULL AND withdrawn_at IS NULL
      AND deleted_at IS NULL AND archived_at IS NULL AND content_key_id IS NULL;

ANALYZE messages;
ANALYZE threads;
ANALYZE blocks;

DROP INDEX IF EXISTS ix_messages_search_vector;
DROP INDEX IF EXISTS ix_threads_search_vector;
DROP INDEX IF EXISTS ix_blocks_search_vector;
DROP INDEX IF EXISTS ix_messages_answered_card_search;
