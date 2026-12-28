-- The counts a provider gives behind a quota share: used and limit (#2857).
-- Additive migration: single-transaction safe, idempotent. NULL: not given.

ALTER TABLE quotas ADD COLUMN IF NOT EXISTS used_count DOUBLE PRECISION;
ALTER TABLE quotas ADD COLUMN IF NOT EXISTS limit_count DOUBLE PRECISION;
