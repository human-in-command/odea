-- Track the active encryption key identifier on the 19 remaining
-- content-classified tables (#1842) so encrypted rows stay explicitly
-- distinguishable from legacy plain rows and reject blank or oversized key IDs.
-- Additive migration: single-transaction safe and idempotent.

ALTER TABLE actions
    ADD COLUMN IF NOT EXISTS content_key_id TEXT;
ALTER TABLE actions
    DROP CONSTRAINT IF EXISTS actions_content_key_id_check;
ALTER TABLE actions
    ADD CONSTRAINT actions_content_key_id_check
    CHECK (content_key_id IS NULL OR length(btrim(content_key_id)) BETWEEN 1 AND 64);

ALTER TABLE agent_feedback
    ADD COLUMN IF NOT EXISTS content_key_id TEXT;
ALTER TABLE agent_feedback
    DROP CONSTRAINT IF EXISTS agent_feedback_content_key_id_check;
ALTER TABLE agent_feedback
    ADD CONSTRAINT agent_feedback_content_key_id_check
    CHECK (content_key_id IS NULL OR length(btrim(content_key_id)) BETWEEN 1 AND 64);

ALTER TABLE breadcrumbs
    ADD COLUMN IF NOT EXISTS content_key_id TEXT;
ALTER TABLE breadcrumbs
    DROP CONSTRAINT IF EXISTS breadcrumbs_content_key_id_check;
ALTER TABLE breadcrumbs
    ADD CONSTRAINT breadcrumbs_content_key_id_check
    CHECK (content_key_id IS NULL OR length(btrim(content_key_id)) BETWEEN 1 AND 64);

ALTER TABLE decisions
    DROP CONSTRAINT IF EXISTS decisions_content_key_id_check;
ALTER TABLE decisions
    ADD CONSTRAINT decisions_content_key_id_check
    CHECK (content_key_id IS NULL OR length(btrim(content_key_id)) BETWEEN 1 AND 64);

ALTER TABLE entry_requests
    ADD COLUMN IF NOT EXISTS content_key_id TEXT;
ALTER TABLE entry_requests
    DROP CONSTRAINT IF EXISTS entry_requests_content_key_id_check;
ALTER TABLE entry_requests
    ADD CONSTRAINT entry_requests_content_key_id_check
    CHECK (content_key_id IS NULL OR length(btrim(content_key_id)) BETWEEN 1 AND 64);

ALTER TABLE gateway_proposals
    ADD COLUMN IF NOT EXISTS content_key_id TEXT;
ALTER TABLE gateway_proposals
    DROP CONSTRAINT IF EXISTS gateway_proposals_content_key_id_check;
ALTER TABLE gateway_proposals
    ADD CONSTRAINT gateway_proposals_content_key_id_check
    CHECK (content_key_id IS NULL OR length(btrim(content_key_id)) BETWEEN 1 AND 64);

ALTER TABLE handoffs
    ADD COLUMN IF NOT EXISTS content_key_id TEXT;
ALTER TABLE handoffs
    DROP CONSTRAINT IF EXISTS handoffs_content_key_id_check;
ALTER TABLE handoffs
    ADD CONSTRAINT handoffs_content_key_id_check
    CHECK (content_key_id IS NULL OR length(btrim(content_key_id)) BETWEEN 1 AND 64);

ALTER TABLE mandate_transfers
    ADD COLUMN IF NOT EXISTS content_key_id TEXT;
ALTER TABLE mandate_transfers
    DROP CONSTRAINT IF EXISTS mandate_transfers_content_key_id_check;
ALTER TABLE mandate_transfers
    ADD CONSTRAINT mandate_transfers_content_key_id_check
    CHECK (content_key_id IS NULL OR length(btrim(content_key_id)) BETWEEN 1 AND 64);

ALTER TABLE pending_agent_invites
    ADD COLUMN IF NOT EXISTS content_key_id TEXT;
ALTER TABLE pending_agent_invites
    DROP CONSTRAINT IF EXISTS pending_agent_invites_content_key_id_check;
ALTER TABLE pending_agent_invites
    ADD CONSTRAINT pending_agent_invites_content_key_id_check
    CHECK (content_key_id IS NULL OR length(btrim(content_key_id)) BETWEEN 1 AND 64);

ALTER TABLE permission_requests
    ADD COLUMN IF NOT EXISTS content_key_id TEXT;
ALTER TABLE permission_requests
    DROP CONSTRAINT IF EXISTS permission_requests_content_key_id_check;
ALTER TABLE permission_requests
    ADD CONSTRAINT permission_requests_content_key_id_check
    CHECK (content_key_id IS NULL OR length(btrim(content_key_id)) BETWEEN 1 AND 64);

ALTER TABLE presets
    ADD COLUMN IF NOT EXISTS content_key_id TEXT;
ALTER TABLE presets
    DROP CONSTRAINT IF EXISTS presets_content_key_id_check;
ALTER TABLE presets
    ADD CONSTRAINT presets_content_key_id_check
    CHECK (content_key_id IS NULL OR length(btrim(content_key_id)) BETWEEN 1 AND 64);

ALTER TABLE request_statuses
    ADD COLUMN IF NOT EXISTS content_key_id TEXT;
ALTER TABLE request_statuses
    DROP CONSTRAINT IF EXISTS request_statuses_content_key_id_check;
ALTER TABLE request_statuses
    ADD CONSTRAINT request_statuses_content_key_id_check
    CHECK (content_key_id IS NULL OR length(btrim(content_key_id)) BETWEEN 1 AND 64);

ALTER TABLE secrets
    ADD COLUMN IF NOT EXISTS content_key_id TEXT;
ALTER TABLE secrets
    DROP CONSTRAINT IF EXISTS secrets_content_key_id_check;
ALTER TABLE secrets
    ADD CONSTRAINT secrets_content_key_id_check
    CHECK (content_key_id IS NULL OR length(btrim(content_key_id)) BETWEEN 1 AND 64);

ALTER TABLE served_welcomes
    ADD COLUMN IF NOT EXISTS content_key_id TEXT;
ALTER TABLE served_welcomes
    DROP CONSTRAINT IF EXISTS served_welcomes_content_key_id_check;
ALTER TABLE served_welcomes
    ADD CONSTRAINT served_welcomes_content_key_id_check
    CHECK (content_key_id IS NULL OR length(btrim(content_key_id)) BETWEEN 1 AND 64);

ALTER TABLE sessions
    ADD COLUMN IF NOT EXISTS content_key_id TEXT;
ALTER TABLE sessions
    DROP CONSTRAINT IF EXISTS sessions_content_key_id_check;
ALTER TABLE sessions
    ADD CONSTRAINT sessions_content_key_id_check
    CHECK (content_key_id IS NULL OR length(btrim(content_key_id)) BETWEEN 1 AND 64);

ALTER TABLE thread_pins
    ADD COLUMN IF NOT EXISTS content_key_id TEXT;
ALTER TABLE thread_pins
    DROP CONSTRAINT IF EXISTS thread_pins_content_key_id_check;
ALTER TABLE thread_pins
    ADD CONSTRAINT thread_pins_content_key_id_check
    CHECK (content_key_id IS NULL OR length(btrim(content_key_id)) BETWEEN 1 AND 64);

ALTER TABLE thread_steps
    ADD COLUMN IF NOT EXISTS content_key_id TEXT;
ALTER TABLE thread_steps
    DROP CONSTRAINT IF EXISTS thread_steps_content_key_id_check;
ALTER TABLE thread_steps
    ADD CONSTRAINT thread_steps_content_key_id_check
    CHECK (content_key_id IS NULL OR length(btrim(content_key_id)) BETWEEN 1 AND 64);

ALTER TABLE threads
    DROP CONSTRAINT IF EXISTS threads_content_key_id_check;
ALTER TABLE threads
    ADD CONSTRAINT threads_content_key_id_check
    CHECK (content_key_id IS NULL OR length(btrim(content_key_id)) BETWEEN 1 AND 64);

ALTER TABLE wakeups
    ADD COLUMN IF NOT EXISTS content_key_id TEXT;
ALTER TABLE wakeups
    DROP CONSTRAINT IF EXISTS wakeups_content_key_id_check;
ALTER TABLE wakeups
    ADD CONSTRAINT wakeups_content_key_id_check
    CHECK (content_key_id IS NULL OR length(btrim(content_key_id)) BETWEEN 1 AND 64);
