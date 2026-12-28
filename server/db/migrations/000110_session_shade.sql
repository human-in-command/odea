-- The shade an agent keeps across screens and handoffs (#2858).
-- Additive migration: single-transaction safe, idempotent. Existing sessions
-- take one shade per handoff chain: its rank among the open chains of the
-- project, else one derived from the code of its first session.

ALTER TABLE sessions ADD COLUMN IF NOT EXISTS shade_slot INTEGER;

WITH RECURSIVE link(previous_id, next_id) AS (
    SELECT session_id, successor_session_id FROM handoffs WHERE successor_session_id IS NOT NULL
    UNION
    SELECT relaunch_of, id FROM sessions WHERE relaunch_of IS NOT NULL
),
chain(id, root_code) AS (
    SELECT s.id, s.code FROM sessions s
    WHERE NOT EXISTS (SELECT 1 FROM link l WHERE l.next_id = s.id)
    UNION
    SELECT l.next_id, c.root_code FROM chain c JOIN link l ON l.previous_id = c.id
),
rooted AS (
    SELECT id, min(root_code) AS root_code FROM chain GROUP BY id
),
open_rank AS (
    SELECT r.root_code, row_number() OVER (
        PARTITION BY m.owner_user_id, COALESCE(s.repository_id::text, a.repo) ORDER BY s.id) - 1 AS n
    FROM sessions s
    JOIN rooted r ON r.id = s.id
    JOIN agents a ON a.id = s.agent_id
    JOIN machines m ON m.id = a.machine_id
    WHERE s.ended_at IS NULL
),
taken AS (
    SELECT root_code, min(n) % 12 AS shade FROM open_rank GROUP BY root_code
)
UPDATE sessions AS target
SET shade_slot = COALESCE(t.shade, ('x' || substr(md5(COALESCE(r.root_code, s.code)), 1, 7))::bit(28)::int % 12)
FROM sessions s
LEFT JOIN rooted r ON r.id = s.id
LEFT JOIN taken t ON t.root_code = r.root_code
WHERE target.id = s.id AND target.shade_slot IS NULL;
