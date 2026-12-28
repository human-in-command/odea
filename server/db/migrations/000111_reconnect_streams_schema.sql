-- Align reconnect_streams with the UI and connector services (#2909).
-- Additive, idempotent, single-transaction safe.

ALTER TABLE reconnect_streams
    ADD COLUMN IF NOT EXISTS card_id BIGINT,
    ADD COLUMN IF NOT EXISTS expires_at TIMESTAMPTZ,
    ALTER COLUMN machine_id DROP NOT NULL;

UPDATE reconnect_streams
SET expires_at = created_at + interval '15 minutes'
WHERE expires_at IS NULL;

ALTER TABLE reconnect_streams
    ALTER COLUMN expires_at SET DEFAULT (now() + interval '15 minutes'),
    ALTER COLUMN expires_at SET NOT NULL;
