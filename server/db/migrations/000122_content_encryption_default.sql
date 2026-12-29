-- Record off as the default content encryption mode for existing installations
-- that already hold data before #1844 so upgrades never turn encryption on
-- unexpectedly, while brand-new empty installations stay unset and start on
-- when a durable ODEA_SECRET_KEY is configured.
-- Additive, idempotent, single-transaction safe.

INSERT INTO platform_settings (key, value)
SELECT 'content_encryption_default', 'off'
WHERE EXISTS (SELECT 1 FROM users)
   OR EXISTS (SELECT 1 FROM threads)
   OR EXISTS (SELECT 1 FROM machines)
   OR EXISTS (SELECT 1 FROM messages)
   OR EXISTS (SELECT 1 FROM documents)
   OR EXISTS (SELECT 1 FROM decks)
   OR EXISTS (SELECT 1 FROM presets)
   OR EXISTS (SELECT 1 FROM attachments)
ON CONFLICT (key) DO NOTHING;
