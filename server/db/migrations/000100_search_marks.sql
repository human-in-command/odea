-- Add content_key_id and keyed search_marks columns with GIN indexes on
-- threads, messages, blocks and decisions, and drop the unused
-- documents.search_vector column and index.
-- Additive, idempotent, single-transaction safe, no CONCURRENTLY.

ALTER TABLE threads
    ADD COLUMN IF NOT EXISTS content_key_id TEXT,
    ADD COLUMN IF NOT EXISTS search_marks   BIGINT[];

CREATE INDEX IF NOT EXISTS ix_threads_search_marks
    ON threads USING GIN (search_marks)
    WHERE search_marks IS NOT NULL;

ALTER TABLE messages
    ADD COLUMN IF NOT EXISTS content_key_id TEXT,
    ADD COLUMN IF NOT EXISTS search_marks   BIGINT[];

CREATE INDEX IF NOT EXISTS ix_messages_search_marks
    ON messages USING GIN (search_marks)
    WHERE search_marks IS NOT NULL;

ALTER TABLE blocks
    ADD COLUMN IF NOT EXISTS content_key_id TEXT,
    ADD COLUMN IF NOT EXISTS search_marks   BIGINT[];

CREATE INDEX IF NOT EXISTS ix_blocks_search_marks
    ON blocks USING GIN (search_marks)
    WHERE search_marks IS NOT NULL;

ALTER TABLE decisions
    ADD COLUMN IF NOT EXISTS content_key_id TEXT,
    ADD COLUMN IF NOT EXISTS search_marks   BIGINT[];

CREATE INDEX IF NOT EXISTS ix_decisions_search_marks
    ON decisions USING GIN (search_marks)
    WHERE search_marks IS NOT NULL;

DROP INDEX IF EXISTS ix_documents_search_vector;
ALTER TABLE documents DROP COLUMN IF EXISTS search_vector;
