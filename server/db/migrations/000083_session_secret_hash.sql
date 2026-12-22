-- Store the SHA-256 (lowercase hex, 64 characters) of a session's secret.
-- Only the hash is kept, never the secret. Existing sessions keep NULL: no
-- backfill, no index. Additive migration: single-transaction safe, idempotent,
-- no CONCURRENTLY.

ALTER TABLE sessions
    ADD COLUMN IF NOT EXISTS secret_hash TEXT;

ALTER TABLE sessions
    DROP CONSTRAINT IF EXISTS sessions_secret_hash_check;

ALTER TABLE sessions
    ADD CONSTRAINT sessions_secret_hash_check
    CHECK (secret_hash IS NULL OR length(secret_hash) = 64);
