-- One code per session lineage (#3111, ADR 0005).
-- Idempotent, single transaction. No row is deleted and no code is rewritten,
-- but sessions.code is no longer unique: going back means restoring the backup.
-- The backfill of 000154 is replayed first: an older server put back in service
-- may have left sessions without a lineage.

-- The planner expects one row and picks nested loops, far slower here.
SET LOCAL enable_nestloop = off;

WITH RECURSIVE
owned AS (
    SELECT s.id, s.agent_id, s.relaunch_of, s.session_key, s.lineage_id,
           a.machine_id, btrim(a.repo) AS repo,
           COALESCE(m.owner_user_id, a.user_id, 0) AS owner_user_id
    FROM sessions s
    JOIN agents a ON a.id = s.agent_id
    LEFT JOIN machines m ON m.id = a.machine_id
),
first_by_predecessor AS (
    SELECT DISTINCT ON (p.id) p.id AS pred, c.id AS succ, h.done_at, h.id AS handoff_id
    FROM handoffs h
    JOIN owned p ON p.id = h.session_id
    JOIN owned c ON c.id = h.successor_session_id
    WHERE h.state = 'done'
      AND c.id > p.id
      AND c.owner_user_id = p.owner_user_id
      AND (c.agent_id = p.agent_id OR (c.machine_id = p.machine_id AND c.repo = p.repo))
    ORDER BY p.id, h.done_at, h.id
),
handoff_link AS (
    SELECT DISTINCT ON (succ) pred, succ
    FROM first_by_predecessor
    ORDER BY succ, done_at, handoff_id
),
resume_link AS (
    SELECT DISTINCT ON (p.id) p.id AS pred, c.id AS succ
    FROM owned c
    JOIN owned p ON p.id = c.relaunch_of
    WHERE c.id > p.id
      AND c.agent_id = p.agent_id
      AND c.session_key = p.session_key
      AND NOT EXISTS (SELECT 1 FROM handoff_link h WHERE h.pred = p.id)
      AND NOT EXISTS (SELECT 1 FROM handoff_link h WHERE h.succ = c.id)
    ORDER BY p.id, c.id
),
link AS (
    SELECT pred, succ, TRUE AS by_handoff FROM handoff_link
    UNION ALL
    SELECT pred, succ, FALSE FROM resume_link
),
-- A chain starts at a session without lineage whose predecessor, if any, has
-- one: it joins that lineage, or gets a new one when it may not.
starts AS (
    SELECT s.id AS root,
           CASE WHEN l.by_handoff OR pl.current_session_id = p.id THEN p.lineage_id END AS lineage_id
    FROM owned s
    LEFT JOIN link l ON l.succ = s.id
    LEFT JOIN owned p ON p.id = l.pred
    LEFT JOIN session_lineages pl ON pl.id = p.lineage_id
    WHERE s.lineage_id IS NULL
      AND (p.id IS NULL OR p.lineage_id IS NOT NULL)
),
chain (root, id) AS (
    SELECT root, root FROM starts
    UNION ALL
    SELECT r.root, l.succ
    FROM chain r
    JOIN link l ON l.pred = r.id
    JOIN owned c ON c.id = l.succ AND c.lineage_id IS NULL
),
tails AS (
    SELECT root, max(id) AS tail FROM chain GROUP BY root
),
created AS (
    INSERT INTO session_lineages (current_session_id)
    SELECT t.tail
    FROM tails t
    JOIN starts s ON s.root = t.root
    WHERE s.lineage_id IS NULL
    ORDER BY t.tail
    RETURNING id, current_session_id
),
target AS (
    SELECT t.root, t.tail, s.lineage_id AS joined, COALESCE(s.lineage_id, c.id) AS lineage_id
    FROM tails t
    JOIN starts s ON s.root = t.root
    LEFT JOIN created c ON c.current_session_id = t.tail
),
assigned AS (
    UPDATE sessions x
    SET lineage_id = g.lineage_id
    FROM chain r
    JOIN target g ON g.root = r.root
    WHERE x.id = r.id AND x.lineage_id IS NULL
)
UPDATE session_lineages sl
SET current_session_id = a.tail
FROM (SELECT joined, max(tail) AS tail FROM target WHERE joined IS NOT NULL GROUP BY joined) a
WHERE sl.id = a.joined;

SET LOCAL enable_nestloop = DEFAULT;

ALTER TABLE session_lineages
    ADD COLUMN IF NOT EXISTS code TEXT;

WITH free AS (
    SELECT DISTINCT ON (s.code) l.id, s.code
    FROM session_lineages l
    JOIN sessions s ON s.id = l.current_session_id
    WHERE l.code IS NULL
      AND NOT EXISTS (SELECT 1 FROM session_lineages taken WHERE taken.code = s.code)
    ORDER BY s.code, s.id DESC
)
UPDATE session_lineages l
SET code = free.code
FROM free
WHERE l.id = free.id;

CREATE UNIQUE INDEX IF NOT EXISTS ux_session_lineages_code
    ON session_lineages (code);

ALTER TABLE sessions
    DROP CONSTRAINT IF EXISTS sessions_code_key;

CREATE INDEX IF NOT EXISTS ix_sessions_code
    ON sessions (code);
