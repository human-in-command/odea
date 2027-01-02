-- Crew pause (manual and automatic on missing required levels), per-wake-up pause,
-- and waiting-handoff level cause for Attention (#1860, #1865).
-- A new thread line says that a crew is paused because a required level is missing.
-- Additive, idempotent, single transaction. No existing row is read or changed.

ALTER TABLE crews ADD COLUMN IF NOT EXISTS paused_at TIMESTAMPTZ;
ALTER TABLE crews ADD COLUMN IF NOT EXISTS paused_by_seat TEXT;
ALTER TABLE crews DROP CONSTRAINT IF EXISTS crews_paused_by_seat_check;
ALTER TABLE crews ADD CONSTRAINT crews_paused_by_seat_check
    CHECK (paused_by_seat IS NULL OR length(paused_by_seat) BETWEEN 1 AND 40);
ALTER TABLE crews DROP CONSTRAINT IF EXISTS crews_paused_pair_check;
ALTER TABLE crews ADD CONSTRAINT crews_paused_pair_check
    CHECK (paused_at IS NOT NULL OR paused_by_seat IS NULL);

CREATE TABLE IF NOT EXISTS crew_seat_absences (
    crew_id      BIGINT NOT NULL REFERENCES crews(id) ON DELETE CASCADE,
    seat_key     TEXT NOT NULL,
    absent_since TIMESTAMPTZ NOT NULL,
    pause_lifted BOOLEAN NOT NULL DEFAULT FALSE,
    lifted_at    TIMESTAMPTZ,
    alerted_at   TIMESTAMPTZ,
    PRIMARY KEY (crew_id, seat_key),
    CONSTRAINT crew_seat_absences_seat_key_check
        CHECK (length(seat_key) BETWEEN 1 AND 40),
    CONSTRAINT crew_seat_absences_lift_pair_check
        CHECK (pause_lifted OR lifted_at IS NULL)
);

ALTER TABLE wakeups ADD COLUMN IF NOT EXISTS paused_at TIMESTAMPTZ;
ALTER TABLE wakeups ADD COLUMN IF NOT EXISTS paused_by_seat TEXT;
ALTER TABLE wakeups ADD COLUMN IF NOT EXISTS missed_due_at TIMESTAMPTZ;
ALTER TABLE wakeups DROP CONSTRAINT IF EXISTS wakeups_paused_by_seat_check;
ALTER TABLE wakeups ADD CONSTRAINT wakeups_paused_by_seat_check
    CHECK (paused_by_seat IS NULL OR length(paused_by_seat) BETWEEN 1 AND 40);
ALTER TABLE wakeups DROP CONSTRAINT IF EXISTS wakeups_paused_pair_check;
ALTER TABLE wakeups ADD CONSTRAINT wakeups_paused_pair_check
    CHECK (paused_at IS NOT NULL OR paused_by_seat IS NULL);

ALTER TABLE handoffs ADD COLUMN IF NOT EXISTS wait_cause TEXT;
ALTER TABLE handoffs ADD COLUMN IF NOT EXISTS waiting_since TIMESTAMPTZ;
ALTER TABLE handoffs DROP CONSTRAINT IF EXISTS handoffs_wait_cause_check;
ALTER TABLE handoffs ADD CONSTRAINT handoffs_wait_cause_check
    CHECK (wait_cause IS NULL OR wait_cause IN ('no_model', 'levels_unread'));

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
        'access_changed', 'question_expired',
        'answer_missing', 'request_unanswered', 'crew_paused'
    ));
