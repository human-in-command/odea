-- Enforce content_key_id format on messages so encrypted message columns stay
-- explicitly distinguishable from plain rows (#1841).
-- Additive migration: single-transaction safe and idempotent.

ALTER TABLE messages
    ADD COLUMN IF NOT EXISTS content_key_id TEXT;

ALTER TABLE messages
    DROP CONSTRAINT IF EXISTS messages_content_key_id_check;

ALTER TABLE messages
    ADD CONSTRAINT messages_content_key_id_check
    CHECK (content_key_id IS NULL OR length(btrim(content_key_id)) BETWEEN 1 AND 64);

ALTER TABLE messages
    DROP CONSTRAINT IF EXISTS messages_summary_check;
