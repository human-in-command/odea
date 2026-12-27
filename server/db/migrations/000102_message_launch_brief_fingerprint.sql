-- Add keyed launch brief fingerprint on messages and relax ciphertext-blocking
-- plain-text upper-bound CHECK constraints on content-classified columns (#1840).
-- Additive migration: single-transaction safe and idempotent.

ALTER TABLE messages
    ADD COLUMN IF NOT EXISTS launch_brief_fingerprint TEXT;

ALTER TABLE messages
    DROP CONSTRAINT IF EXISTS messages_launch_brief_fingerprint_check;

ALTER TABLE messages
    ADD CONSTRAINT messages_launch_brief_fingerprint_check
    CHECK (launch_brief_fingerprint IS NULL OR length(launch_brief_fingerprint) = 64);

CREATE INDEX IF NOT EXISTS ix_messages_launch_brief_fingerprint
    ON messages (thread_id, launch_brief_fingerprint)
    WHERE launch_brief_fingerprint IS NOT NULL;

ALTER TABLE presets
    DROP CONSTRAINT IF EXISTS presets_title_check;
ALTER TABLE presets
    ADD CONSTRAINT presets_title_check CHECK (length(title) >= 1);

ALTER TABLE served_welcomes
    DROP CONSTRAINT IF EXISTS served_welcomes_body_check;

ALTER TABLE threads
    DROP CONSTRAINT IF EXISTS threads_subject_check;
ALTER TABLE threads
    ADD CONSTRAINT threads_subject_check CHECK (length(subject) >= 3);

ALTER TABLE threads
    DROP CONSTRAINT IF EXISTS threads_goal_check;
ALTER TABLE threads
    ADD CONSTRAINT threads_goal_check CHECK (goal IS NULL OR length(goal) >= 1);

ALTER TABLE thread_steps
    DROP CONSTRAINT IF EXISTS thread_steps_body_check;
ALTER TABLE thread_steps
    ADD CONSTRAINT thread_steps_body_check CHECK (length(body) >= 1);

ALTER TABLE thread_pins
    DROP CONSTRAINT IF EXISTS thread_pins_check;
ALTER TABLE thread_pins
    ADD CONSTRAINT thread_pins_check CHECK (note IS NULL OR kind = 'waiting');

ALTER TABLE decks
    DROP CONSTRAINT IF EXISTS decks_title_check;
ALTER TABLE decks
    ADD CONSTRAINT decks_title_check CHECK (length(title) >= 1);

ALTER TABLE decks
    DROP CONSTRAINT IF EXISTS decks_question_length_check;
ALTER TABLE decks
    ADD CONSTRAINT decks_question_length_check CHECK (question IS NULL OR char_length(question) >= 1);

ALTER TABLE documents
    DROP CONSTRAINT IF EXISTS documents_title_check;
ALTER TABLE documents
    ADD CONSTRAINT documents_title_check CHECK (length(title) >= 1);

ALTER TABLE documents
    DROP CONSTRAINT IF EXISTS documents_content_check;
ALTER TABLE documents
    ADD CONSTRAINT documents_content_check CHECK (length(content) >= 1);

ALTER TABLE messages
    DROP CONSTRAINT IF EXISTS messages_summary_check;

ALTER TABLE request_statuses
    DROP CONSTRAINT IF EXISTS request_statuses_result_check;

ALTER TABLE decisions
    DROP CONSTRAINT IF EXISTS decisions_text_check;

ALTER TABLE mandate_transfers
    DROP CONSTRAINT IF EXISTS mandate_transfers_line_check;

ALTER TABLE entry_requests
    DROP CONSTRAINT IF EXISTS entry_requests_reason_check;
ALTER TABLE entry_requests
    ADD CONSTRAINT entry_requests_reason_check CHECK (length(reason) >= 1);

ALTER TABLE entry_requests
    DROP CONSTRAINT IF EXISTS entry_requests_decision_note_check;

ALTER TABLE breadcrumbs
    DROP CONSTRAINT IF EXISTS breadcrumbs_line_check;

ALTER TABLE blocks
    DROP CONSTRAINT IF EXISTS blocks_content_check;
ALTER TABLE blocks
    ADD CONSTRAINT blocks_content_check CHECK (content IS NULL OR length(content) >= 1);

ALTER TABLE blocks
    DROP CONSTRAINT IF EXISTS blocks_caption_check;
ALTER TABLE blocks
    ADD CONSTRAINT blocks_caption_check CHECK (caption IS NULL OR length(caption) >= 1);

ALTER TABLE block_proposals
    DROP CONSTRAINT IF EXISTS block_proposals_content_check;
ALTER TABLE block_proposals
    ADD CONSTRAINT block_proposals_content_check CHECK (content IS NULL OR length(content) >= 1);

ALTER TABLE block_proposals
    DROP CONSTRAINT IF EXISTS block_proposals_caption_check;
ALTER TABLE block_proposals
    ADD CONSTRAINT block_proposals_caption_check CHECK (caption IS NULL OR length(caption) >= 1);

ALTER TABLE block_proposals
    DROP CONSTRAINT IF EXISTS block_proposals_reason_check;
ALTER TABLE block_proposals
    ADD CONSTRAINT block_proposals_reason_check CHECK (reason IS NULL OR length(reason) >= 1);

ALTER TABLE block_proposals
    DROP CONSTRAINT IF EXISTS block_proposals_decision_reason_check;
ALTER TABLE block_proposals
    ADD CONSTRAINT block_proposals_decision_reason_check CHECK (decision_reason IS NULL OR length(decision_reason) >= 1);

ALTER TABLE block_remarks
    DROP CONSTRAINT IF EXISTS block_remarks_body_check;
ALTER TABLE block_remarks
    ADD CONSTRAINT block_remarks_body_check CHECK (length(body) >= 1);

ALTER TABLE secrets
    DROP CONSTRAINT IF EXISTS secrets_note_check;

ALTER TABLE handoffs
    DROP CONSTRAINT IF EXISTS handoffs_handoff_note_check;

ALTER TABLE wakeups
    DROP CONSTRAINT IF EXISTS wakeups_body_check;
ALTER TABLE wakeups
    ADD CONSTRAINT wakeups_body_check CHECK (length(body) >= 1);

ALTER TABLE permission_requests
    DROP CONSTRAINT IF EXISTS permission_requests_reason_check;
