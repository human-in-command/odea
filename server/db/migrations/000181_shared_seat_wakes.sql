-- A participant whose seat has several sessions in a standing thread is woken in the name of its seat (#2607).
-- Every existing participant keeps its setting until its seat is settled again.
-- Additive, idempotent, single transaction. No existing row is read or changed.

ALTER TABLE thread_participants
    ADD COLUMN IF NOT EXISTS woken_for_seat BOOLEAN NOT NULL DEFAULT FALSE;
