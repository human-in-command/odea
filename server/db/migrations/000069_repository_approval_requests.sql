-- Allow pending repository approval proposals ('detected') on inventory_choices,
-- recording when the approval was requested and an optional proposed display name.
-- Additive migration: single-transaction safe, idempotent, no CONCURRENTLY.

ALTER TABLE inventory_choices
    DROP CONSTRAINT IF EXISTS inventory_choices_state_check;

ALTER TABLE inventory_choices
    ADD CONSTRAINT inventory_choices_state_check
    CHECK (state IN ('confirmed', 'excluded') OR (kind = 'repository' AND state = 'detected'));

ALTER TABLE inventory_choices
    ADD COLUMN IF NOT EXISTS requested_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS requested_name TEXT;

ALTER TABLE inventory_choices
    DROP CONSTRAINT IF EXISTS inventory_choices_requested_name_check;

ALTER TABLE inventory_choices
    ADD CONSTRAINT inventory_choices_requested_name_check
    CHECK (requested_name IS NULL OR length(requested_name) BETWEEN 1 AND 200);
