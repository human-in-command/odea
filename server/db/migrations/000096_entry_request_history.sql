-- Keep resolved, rejected, dismissed, and expired join requests in entry_requests
-- so For You history can display their outcome instead of losing them on DELETE.
-- Additive migration: single-transaction safe, idempotent, no CONCURRENTLY.

ALTER TABLE entry_requests
    ADD COLUMN IF NOT EXISTS state TEXT NOT NULL DEFAULT 'pending',
    ADD COLUMN IF NOT EXISTS decided_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS decision_note TEXT;

ALTER TABLE entry_requests DROP CONSTRAINT IF EXISTS entry_requests_state_check;
ALTER TABLE entry_requests ADD CONSTRAINT entry_requests_state_check
    CHECK (state IN ('pending', 'approved', 'rejected', 'dismissed', 'expired'));

ALTER TABLE entry_requests DROP CONSTRAINT IF EXISTS entry_requests_decision_note_check;
ALTER TABLE entry_requests ADD CONSTRAINT entry_requests_decision_note_check
    CHECK (decision_note IS NULL OR length(decision_note) <= 300);

CREATE OR REPLACE FUNCTION resolve_entry_requests_on_join() RETURNS trigger AS $$
BEGIN
    UPDATE entry_requests er
       SET resolved_at = now(),
           state = CASE
               WHEN er.session_id IS NOT NULL AND EXISTS (
                   SELECT 1 FROM sessions s
                   WHERE s.id = er.session_id AND s.ended_at IS NOT NULL AND er.resolved_at = s.ended_at
               ) THEN 'expired'
               ELSE 'approved'
           END
     WHERE er.thread_id = NEW.thread_id
       AND er.resolved_at IS NULL
       AND ((NEW.session_id IS NOT NULL AND er.session_id = NEW.session_id)
            OR (NEW.session_id IS NULL AND er.agent_id = NEW.agent_id));
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

UPDATE entry_requests er
   SET state = CASE
       WHEN EXISTS (
           SELECT 1 FROM thread_participants tp
           WHERE tp.thread_id = er.thread_id
             AND ((tp.session_id IS NOT NULL AND tp.session_id = er.session_id)
                  OR (tp.session_id IS NULL AND tp.agent_id = er.agent_id))
       ) THEN 'approved'
       WHEN er.session_id IS NOT NULL AND EXISTS (
           SELECT 1 FROM sessions s
           WHERE s.id = er.session_id
             AND s.ended_at IS NOT NULL
             AND er.resolved_at = s.ended_at
       ) THEN 'expired'
       WHEN er.session_id IS NOT NULL AND EXISTS (
           SELECT 1 FROM sessions s
           WHERE s.id = er.session_id
             AND s.ended_at IS NOT NULL
       ) THEN 'approved'
       ELSE 'expired'
   END
 WHERE er.resolved_at IS NOT NULL
   AND er.state = 'pending';

CREATE INDEX IF NOT EXISTS ix_entry_requests_resolved
    ON entry_requests (resolved_at DESC, id DESC)
    WHERE resolved_at IS NOT NULL;

CREATE INDEX IF NOT EXISTS ix_actions_launch_consent_lookup
    ON actions (type, target_installation_id)
    WHERE target_installation_id IS NOT NULL
      AND state NOT IN ('requested', 'in_progress');
