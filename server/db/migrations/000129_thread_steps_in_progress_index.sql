-- Deduplicate any existing in-progress steps per thread before recreating the
-- partial unique index dropped in 000115_schema_hygiene.sql. Keep the most
-- recent in-progress row by status_at then id and move the rest to to_discuss
-- without deleting any row.
WITH ranked AS (
    SELECT id,
           ROW_NUMBER() OVER (
               PARTITION BY thread_id
               ORDER BY status_at DESC NULLS LAST, id DESC
           ) AS rn
    FROM thread_steps
    WHERE status = 'in_progress'
)
UPDATE thread_steps ts
SET status = 'to_discuss',
    status_at = now(),
    updated_at = now()
FROM ranked r
WHERE ts.id = r.id
  AND r.rn > 1;

CREATE UNIQUE INDEX IF NOT EXISTS ux_thread_steps_in_progress
    ON thread_steps (thread_id)
    WHERE status = 'in_progress';
