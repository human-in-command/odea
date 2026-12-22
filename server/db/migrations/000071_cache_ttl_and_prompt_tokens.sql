-- Store split cache write durations (5m / 1h) and per-minute request-weighted
-- average prompt tokens per call (#1347).
-- Additive migration: single-transaction safe, idempotent, no CONCURRENTLY.
-- Pre-existing rows keep NULL (unreported, never guessed or rewritten).

ALTER TABLE session_metrics
    ADD COLUMN IF NOT EXISTS tokens_cache_write_5m BIGINT,
    ADD COLUMN IF NOT EXISTS tokens_cache_write_1h BIGINT,
    ADD COLUMN IF NOT EXISTS tokens_prompt_per_call BIGINT;

ALTER TABLE session_metrics
    DROP CONSTRAINT IF EXISTS session_metrics_tokens_cache_write_5m_check,
    DROP CONSTRAINT IF EXISTS session_metrics_tokens_cache_write_1h_check,
    DROP CONSTRAINT IF EXISTS session_metrics_tokens_prompt_per_call_check;

ALTER TABLE session_metrics
    ADD CONSTRAINT session_metrics_tokens_cache_write_5m_check
    CHECK (tokens_cache_write_5m IS NULL OR tokens_cache_write_5m >= 0),
    ADD CONSTRAINT session_metrics_tokens_cache_write_1h_check
    CHECK (tokens_cache_write_1h IS NULL OR tokens_cache_write_1h >= 0),
    ADD CONSTRAINT session_metrics_tokens_prompt_per_call_check
    CHECK (tokens_prompt_per_call IS NULL OR tokens_prompt_per_call >= 0);

ALTER TABLE activity_minutes
    ADD COLUMN IF NOT EXISTS cache_write_5m_tokens BIGINT,
    ADD COLUMN IF NOT EXISTS cache_write_1h_tokens BIGINT,
    ADD COLUMN IF NOT EXISTS prompt_tokens_per_call BIGINT;

ALTER TABLE activity_minutes
    DROP CONSTRAINT IF EXISTS activity_minutes_cache_write_5m_tokens_check,
    DROP CONSTRAINT IF EXISTS activity_minutes_cache_write_1h_tokens_check,
    DROP CONSTRAINT IF EXISTS activity_minutes_prompt_tokens_per_call_check;

ALTER TABLE activity_minutes
    ADD CONSTRAINT activity_minutes_cache_write_5m_tokens_check
    CHECK (cache_write_5m_tokens IS NULL OR cache_write_5m_tokens >= 0),
    ADD CONSTRAINT activity_minutes_cache_write_1h_tokens_check
    CHECK (cache_write_1h_tokens IS NULL OR cache_write_1h_tokens >= 0),
    ADD CONSTRAINT activity_minutes_prompt_tokens_per_call_check
    CHECK (prompt_tokens_per_call IS NULL OR prompt_tokens_per_call >= 0);
