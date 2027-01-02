-- A thread that existed before its crew and that the owner linked to a thread of the plan, who
-- the owner let read its past, and the gaps that only come from the move (#3513).
-- Additive, idempotent, single transaction. No existing row is changed.

ALTER TABLE crew_threads
    ADD COLUMN IF NOT EXISTS linked_at TIMESTAMPTZ;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'crew_threads_linked_check') THEN
        ALTER TABLE crew_threads ADD CONSTRAINT crew_threads_linked_check
            CHECK (linked_at IS NULL OR plan_object = 'thread');
    END IF;
END $$;

CREATE TABLE IF NOT EXISTS crew_thread_readers (
    thread_id BIGINT NOT NULL REFERENCES crew_threads(thread_id),
    party     TEXT NOT NULL CHECK (party IN ('seat', 'owner_agents', 'outside')),
    seat_key  TEXT NOT NULL CHECK (length(seat_key) <= 40),
    PRIMARY KEY (thread_id, party, seat_key),
    CHECK ((party = 'seat') = (seat_key <> ''))
);

ALTER TABLE structure_observations
    ADD COLUMN IF NOT EXISTS is_from_move BOOLEAN NOT NULL DEFAULT FALSE;
