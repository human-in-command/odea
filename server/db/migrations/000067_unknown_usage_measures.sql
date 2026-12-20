-- Keep unknown cache writes and model call counts apart from zero (#1335).
-- Additive migration: single-transaction safe, idempotent, no CONCURRENTLY.
-- Pre-existing rows keep their stored integers (never guessed or rewritten);
-- new rows with unreported measures store NULL.

ALTER TABLE activity_minutes
    ALTER COLUMN cache_write_tokens DROP NOT NULL,
    ALTER COLUMN cache_write_tokens SET DEFAULT NULL,
    ALTER COLUMN requests DROP NOT NULL,
    ALTER COLUMN requests SET DEFAULT NULL;

ALTER TABLE activity_minutes
    DROP CONSTRAINT IF EXISTS activity_minutes_cache_write_tokens_check,
    DROP CONSTRAINT IF EXISTS activity_minutes_requests_check;

ALTER TABLE activity_minutes
    ADD CONSTRAINT activity_minutes_cache_write_tokens_check
    CHECK (cache_write_tokens IS NULL OR cache_write_tokens >= 0),
    ADD CONSTRAINT activity_minutes_requests_check
    CHECK (requests IS NULL OR requests >= 0);
