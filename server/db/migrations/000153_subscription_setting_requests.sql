-- The request to the owner of a subscription may ask for a setting as well as for a
-- key (#3383). The previous release keeps writing its key requests: every new column
-- has a default or may be null.
-- Additive, idempotent, single-transaction safe.
-- To go back: delete the rows whose change is not 'entrust_key'.

ALTER TABLE credential_entrustments
    ADD COLUMN IF NOT EXISTS change TEXT NOT NULL DEFAULT 'entrust_key'
        CHECK (change IN ('entrust_key', 'mode', 'preferred_tool', 'prompt_cache_ttl')),
    ADD COLUMN IF NOT EXISTS value_before TEXT,
    ADD COLUMN IF NOT EXISTS value_asked TEXT,
    ADD COLUMN IF NOT EXISTS message_id BIGINT REFERENCES messages(id) ON DELETE SET NULL;

ALTER TABLE credential_entrustments
    ALTER COLUMN machine_id DROP NOT NULL,
    ALTER COLUMN account_key DROP NOT NULL;

ALTER TABLE credential_entrustments
    DROP CONSTRAINT IF EXISTS credential_entrustments_change_facts;

ALTER TABLE credential_entrustments
    ADD CONSTRAINT credential_entrustments_change_facts CHECK (
        CASE WHEN change = 'entrust_key'
             THEN machine_id IS NOT NULL AND account_key IS NOT NULL
             ELSE value_before IS NOT NULL AND value_asked IS NOT NULL
        END);

CREATE INDEX IF NOT EXISTS ix_credential_entrustments_message
    ON credential_entrustments (message_id)
    WHERE message_id IS NOT NULL;
