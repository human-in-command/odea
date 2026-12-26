-- Track each session's lowest valid fill context_used so the post-return
-- auto-handoff guard distinguishes a light start that filled up from a loop.
-- Additive migration: single-transaction safe, idempotent, no CONCURRENTLY.

ALTER TABLE session_metrics
    ADD COLUMN IF NOT EXISTS context_used_min INTEGER;

ALTER TABLE session_metrics
    DROP CONSTRAINT IF EXISTS session_metrics_context_used_min_check;

ALTER TABLE session_metrics
    ADD CONSTRAINT session_metrics_context_used_min_check
    CHECK (context_used_min IS NULL OR context_used_min >= 0);
