-- Track the last parent outage episode notified for a spawned session (#3079).
-- Additive, idempotent, single-transaction safe.

ALTER TABLE sessions
    ADD COLUMN IF NOT EXISTS parent_outage_episode TEXT;
