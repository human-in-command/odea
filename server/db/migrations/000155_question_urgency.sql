-- Urgency and expiry of human questions (#3060): messages.urgency (blocking,
-- normal by default, background), messages.expires_at for a timed question, and
-- messages.expired_at once the expiry closed it unanswered. An expired question
-- is withdrawn (withdrawn_at set, withdrawn_by NULL) and writes one system line
-- of the new question_expired event.
-- Additive, idempotent, single-transaction safe.

ALTER TABLE messages
    ADD COLUMN IF NOT EXISTS urgency TEXT NOT NULL DEFAULT 'normal',
    ADD COLUMN IF NOT EXISTS expires_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS expired_at TIMESTAMPTZ;

DO $$
BEGIN
    ALTER TABLE messages
        ADD CONSTRAINT messages_urgency_check
        CHECK (urgency IN ('blocking', 'normal', 'background'));
EXCEPTION
    WHEN duplicate_object THEN NULL;
END $$;

DO $$
BEGIN
    ALTER TABLE messages
        ADD CONSTRAINT messages_urgency_expiry_check
        CHECK (NOT (urgency = 'background' AND expires_at IS NOT NULL));
EXCEPTION
    WHEN duplicate_object THEN NULL;
END $$;

DO $$
BEGIN
    ALTER TABLE messages
        ADD CONSTRAINT messages_expired_pair_check
        CHECK (expired_at IS NULL OR (expires_at IS NOT NULL AND withdrawn_at IS NOT NULL));
EXCEPTION
    WHEN duplicate_object THEN NULL;
END $$;

CREATE INDEX IF NOT EXISTS ix_messages_open_expiring
    ON messages (expires_at)
    WHERE kind = 'request' AND expires_at IS NOT NULL AND withdrawn_at IS NULL AND deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS ix_messages_expired_session
    ON messages (author_session)
    WHERE expired_at IS NOT NULL;

CREATE INDEX IF NOT EXISTS ix_messages_open_timed_session
    ON messages (author_session)
    WHERE kind = 'request' AND expires_at IS NOT NULL AND withdrawn_at IS NULL AND deleted_at IS NULL;

ALTER TABLE request_statuses DROP CONSTRAINT IF EXISTS chk_request_statuses_closed_cause;
ALTER TABLE request_statuses ADD CONSTRAINT chk_request_statuses_closed_cause
    CHECK (closed_cause IS NULL OR closed_cause IN ('left_thread', 'session_ended', 'expired'));

ALTER TABLE messages DROP CONSTRAINT IF EXISTS messages_event_check;
ALTER TABLE messages ADD CONSTRAINT messages_event_check
    CHECK (event IS NULL OR event IN (
        'opened', 'invited', 'joined', 'removed', 'closed',
        'closed_cold', 'closed_no_agent', 'reopened', 'renamed', 'goal',
        'step_added', 'step_status', 'step_removed', 'mandate',
        'document', 'launch', 'launch_done', 'launch_failed',
        'end_requested', 'end_done', 'end_failed', 'end_warned',
        'effort', 'request_withdrawn', 'question_closed', 'wake',
        'left', 'block_status', 'block_remark', 'document_remark',
        'waiting_turn', 'secret_for_human',
        'invite_pending', 'invite_approved', 'invite_refused',
        'gateway_proposal', 'gateway_proposal_decided',
        'question_reminder', 'answer_automatic', 'answer_corrected',
        'access_changed', 'question_expired'
    ));
