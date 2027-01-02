-- Record explicitly when a request has returned to its requester seat (#3706).
-- Existing rows keep FALSE rather than guessing from left_seats.
-- Additive, idempotent, single transaction. No existing row is read or changed.

ALTER TABLE seat_waits
    ADD COLUMN IF NOT EXISTS is_at_requester BOOLEAN NOT NULL DEFAULT FALSE;
