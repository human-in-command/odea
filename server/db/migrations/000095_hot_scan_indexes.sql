-- Indexes for the hot queries that scanned whole tables: the spawn edges of the thread
-- activity view, the undelivered messages of a session and the unseen handoffs of "For you".
-- Additive migration: single-transaction safe, idempotent, no CONCURRENTLY.

-- Spawn edges are matched on the requester, the target or the session named by the result.
-- The indexes of 000028 only cover actions that have a requester session. The action type
-- is a query parameter, so these indexes do not depend on it.
CREATE INDEX IF NOT EXISTS ix_actions_requester_session
    ON actions (requester_session_id)
    WHERE requester_session_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS ix_actions_target_session
    ON actions (target_session_id)
    WHERE target_session_id IS NOT NULL;

-- The expression is the one used by the query.
CREATE INDEX IF NOT EXISTS ix_actions_result_session
    ON actions ((CASE WHEN (result->>'session_id') ~ '^[0-9]{1,18}$' THEN (result->>'session_id')::bigint END));

CREATE INDEX IF NOT EXISTS ix_thread_participants_session
    ON thread_participants (session_id, thread_id)
    WHERE session_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS ix_handoffs_unseen
    ON handoffs (owner_user_id, requested_at DESC)
    WHERE seen_at IS NULL AND state IN ('abandoned', 'done');

CREATE INDEX IF NOT EXISTS ix_handoffs_session_done
    ON handoffs (session_id, id)
    WHERE state = 'done';

CREATE INDEX IF NOT EXISTS ix_reactions_session_created
    ON reactions (session_id, created_at)
    WHERE session_id IS NOT NULL;
