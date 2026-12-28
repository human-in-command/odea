-- One source of truth for the session deliverer, the document pin and the
-- file-to-message link (#2913, lot 1). Additive, idempotent,
-- single-transaction safe. The retired columns stay until a major version.
--
-- The legacy importer and the PostgreSQL tests run this file again after they
-- write rows the old way (postgres.ConsolidateRetiredColumns).

-- 1. session_deliverers replaces sessions.deliverer and sessions.deliverer_at.
--    renewed_at is the time of the latest claim; claimed_at stays the first one.
ALTER TABLE session_deliverers ADD COLUMN IF NOT EXISTS renewed_at TIMESTAMPTZ;

UPDATE session_deliverers sd
SET renewed_at = COALESCE(s.deliverer_at, sd.claimed_at)
FROM sessions s
WHERE s.id = sd.session_id AND sd.renewed_at IS NULL;

INSERT INTO session_deliverers (session_id, machine_id, deliverer, claimed_at, heartbeat_at, renewed_at)
SELECT s.id, a.machine_id, s.deliverer,
       COALESCE(s.deliverer_at, s.last_seen_at),
       COALESCE(s.deliverer_at, s.last_seen_at),
       COALESCE(s.deliverer_at, 'epoch'::timestamptz)
FROM sessions s
JOIN agents a ON a.id = s.agent_id
WHERE s.deliverer IS NOT NULL AND s.ended_at IS NULL
ON CONFLICT (session_id) DO NOTHING;

ALTER TABLE session_deliverers
    ALTER COLUMN renewed_at SET DEFAULT now(),
    ALTER COLUMN renewed_at SET NOT NULL;

-- The claim moved: emptied so that running this again cannot revive a released one.
UPDATE sessions SET deliverer = NULL, deliverer_at = NULL
WHERE deliverer IS NOT NULL OR deliverer_at IS NOT NULL;

-- 2. deck_threads.pinned_at/pinned_by replaces decks.pinned_at/pinned_by: the
--    pin of a document belongs to its link with a thread.
INSERT INTO deck_threads (
    deck_id, thread_id, is_origin, access_mode, attached_at, attached_by_agent, attached_by_session
)
SELECT d.id, d.thread_id, TRUE, 'edit', d.created_at, d.owner_agent, d.created_session
FROM decks d
ON CONFLICT (deck_id, thread_id) DO NOTHING;

UPDATE deck_threads dt
SET pinned_at = COALESCE(dt.pinned_at, d.pinned_at),
    pinned_by = COALESCE(dt.pinned_by, d.pinned_by)
FROM decks d
WHERE d.id = dt.deck_id AND d.thread_id = dt.thread_id
  AND (d.pinned_at IS NOT NULL OR d.pinned_by IS NOT NULL);

-- The pin moved: emptied so that running this again cannot pin an unpinned one.
UPDATE decks SET pinned_at = NULL, pinned_by = NULL
WHERE pinned_at IS NOT NULL OR pinned_by IS NOT NULL;

-- 3. message_files replaces attachments.message_id. upload marks the link made
--    by the upload itself, which attachments.message_id used to record.
ALTER TABLE message_files ADD COLUMN IF NOT EXISTS upload BOOLEAN NOT NULL DEFAULT FALSE;

INSERT INTO message_files (message_id, attachment_id, position)
SELECT a.message_id, a.id,
       1 + COALESCE((SELECT max(mf.position) FROM message_files mf WHERE mf.message_id = a.message_id), 0)
FROM attachments a
WHERE a.message_id IS NOT NULL
  AND NOT EXISTS (
      SELECT 1 FROM message_files mf WHERE mf.message_id = a.message_id AND mf.attachment_id = a.id
  );

UPDATE message_files mf
SET upload = TRUE
FROM attachments a
WHERE a.id = mf.attachment_id AND a.message_id = mf.message_id AND NOT mf.upload;

CREATE UNIQUE INDEX IF NOT EXISTS ux_message_files_upload_attachment
    ON message_files (attachment_id) WHERE upload;
CREATE UNIQUE INDEX IF NOT EXISTS ux_message_files_upload_message
    ON message_files (message_id) WHERE upload;
