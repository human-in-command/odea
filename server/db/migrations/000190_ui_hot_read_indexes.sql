-- Partial indexes for hot UI read paths (#3764).
-- Additive, idempotent, single-transaction safe.

CREATE INDEX IF NOT EXISTS ix_messages_thread_document_event
    ON messages (thread_id, id)
    WHERE event = 'document';

CREATE INDEX IF NOT EXISTS ix_wakeups_thread_active_next_fire
    ON wakeups (thread_id, next_fire_at, id)
    WHERE state = 'active' AND next_fire_at IS NOT NULL;

CREATE INDEX IF NOT EXISTS ix_credential_entrustments_account_entrust_key
    ON credential_entrustments (tool_account_id, id DESC)
    WHERE change = 'entrust_key';
