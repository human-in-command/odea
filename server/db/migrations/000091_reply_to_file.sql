-- A reply may answer one file of the message it replies to (GH #2295).
--
-- The column names that file. It is empty for every earlier message and for a
-- reply to the whole message. No row is rewritten.
--
-- Additive, idempotent, single transaction.
--
-- Going back: the previous version runs on the migrated database as it is.
-- Removing the column is optional:
--
--   ALTER TABLE messages DROP COLUMN IF EXISTS reply_to_attachment_id;
--   DELETE FROM schema_migrations WHERE version = '000091_reply_to_file.sql';

ALTER TABLE messages ADD COLUMN IF NOT EXISTS reply_to_attachment_id BIGINT
    REFERENCES attachments(id) ON DELETE SET NULL;
