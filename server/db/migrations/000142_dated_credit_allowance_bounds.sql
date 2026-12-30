-- Start of a measured quota or credit period, to pace dated credits (#3259).
-- Additive migration: single-transaction safe, idempotent. Old rows keep NULL.

ALTER TABLE quotas ADD COLUMN IF NOT EXISTS starts_at TIMESTAMPTZ;
