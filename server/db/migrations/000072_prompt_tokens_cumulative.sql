-- Store exact cumulative prompt tokens on session_metrics and per-minute
-- exact prompt-token deltas on activity_minutes (#1347).
-- Additive migration: single-transaction safe, idempotent, no CONCURRENTLY.
-- Pre-existing rows keep NULL (unreported, never guessed or rewritten).

ALTER TABLE session_metrics
    ADD COLUMN IF NOT EXISTS tokens_prompt BIGINT;

ALTER TABLE session_metrics
    DROP CONSTRAINT IF EXISTS session_metrics_tokens_prompt_check;

ALTER TABLE session_metrics
    ADD CONSTRAINT session_metrics_tokens_prompt_check
    CHECK (tokens_prompt IS NULL OR tokens_prompt >= 0);

ALTER TABLE activity_minutes
    ADD COLUMN IF NOT EXISTS prompt_tokens BIGINT;

ALTER TABLE activity_minutes
    DROP CONSTRAINT IF EXISTS activity_minutes_prompt_tokens_check;

ALTER TABLE activity_minutes
    ADD CONSTRAINT activity_minutes_prompt_tokens_check
    CHECK (prompt_tokens IS NULL OR prompt_tokens >= 0);
