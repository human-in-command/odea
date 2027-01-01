-- When the seat above was told, once, that a quiet thread still waits for its answer (#3533, ADR 0006).
-- Additive, idempotent, single transaction. No existing row is read or changed.

ALTER TABLE crew_threads
    ADD COLUMN IF NOT EXISTS quiet_told_at TIMESTAMPTZ;
