-- The usage screen reads usage_hours by period, and its oldest hour (#3563).
-- Additive migration: single-transaction safe, idempotent, no CONCURRENTLY.

CREATE INDEX IF NOT EXISTS ix_usage_hours_hour ON usage_hours (hour);
