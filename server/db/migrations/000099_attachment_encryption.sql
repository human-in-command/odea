-- Track the active encryption key identifier on attachments so encrypted names
-- and chunked object payloads stay explicitly distinguishable from plain rows.
-- Additive migration: single-transaction safe and idempotent.

ALTER TABLE attachments
    ADD COLUMN IF NOT EXISTS content_key_id TEXT;

ALTER TABLE attachments
    DROP CONSTRAINT IF EXISTS attachments_content_key_id_check;

ALTER TABLE attachments
    ADD CONSTRAINT attachments_content_key_id_check
    CHECK (content_key_id IS NULL OR length(btrim(content_key_id)) BETWEEN 1 AND 64);

ALTER TABLE attachments
    DROP CONSTRAINT IF EXISTS attachments_name_check;

ALTER TABLE attachments
    ADD CONSTRAINT attachments_name_check
    CHECK (
        length(name) >= 1
        AND (
            (content_key_id IS NULL AND length(name) <= 120)
            OR (content_key_id IS NOT NULL AND length(name) <= 2048)
        )
    );
