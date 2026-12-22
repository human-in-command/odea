-- Automatic answers to cards: the message that carries one and the message that
-- corrects it each have their own event.
-- Additive migration (one CHECK list widened): single-transaction safe,
-- idempotent, no CONCURRENTLY.

-- Same list as 000063 (the last definition), plus the two answer events.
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
        'question_reminder', 'answer_automatic', 'answer_corrected'
    ));
