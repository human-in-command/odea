-- Connector incidents name their session by number (#3107).
-- Additive migration: single-transaction safe, idempotent, no CONCURRENTLY.

ALTER TABLE connector_incidents
    ADD COLUMN IF NOT EXISTS session_id BIGINT REFERENCES sessions(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_connector_incidents_session_id_kind_created_at
    ON connector_incidents (session_id, kind, created_at DESC);

UPDATE connector_incidents i
SET session_id = s.id
FROM sessions s
JOIN agents a ON a.id = s.agent_id
JOIN machines m ON m.id = a.machine_id
WHERE i.session_id IS NULL
  AND i.details->>'session_id' = s.id::text
  AND (i.owner_user_id IS NULL OR m.owner_user_id = i.owner_user_id)
  AND (m.name = i.machine OR i.kind IN ('auto_handoff_suspended', 'config_drift'));

UPDATE connector_incidents i
SET session_id = found.session_id
FROM (
    SELECT c.id AS incident_id, MIN(s.id) AS session_id
    FROM connector_incidents c
    JOIN sessions s ON s.code = c.session_code
    JOIN agents a ON a.id = s.agent_id
    JOIN machines m ON m.id = a.machine_id
    WHERE c.session_id IS NULL
      AND c.session_code <> ''
      AND c.details->>'session_id' IS NULL
      AND m.name = c.machine
      AND (c.owner_user_id IS NULL OR m.owner_user_id = c.owner_user_id)
    GROUP BY c.id
    HAVING COUNT(*) = 1
) found
WHERE i.id = found.incident_id;
