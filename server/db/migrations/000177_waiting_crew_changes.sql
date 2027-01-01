-- A change that takes something from a held seat waits, for each crew, until the seats concerned
-- are ready (#3512). The crew keeps following its former version until then.
-- Additive, idempotent, single transaction.

-- No state: the change is a request that was not accepted. Every change accepted so far applied at once.
ALTER TABLE structure_change_crews
    ADD COLUMN IF NOT EXISTS state TEXT
        CONSTRAINT structure_change_crews_state_check CHECK (state IN ('applied', 'waiting', 'replaced')),
    ADD COLUMN IF NOT EXISTS settled_at TIMESTAMPTZ;

UPDATE structure_change_crews touched
SET state = 'applied', settled_at = COALESCE(ch.closed_at, ch.created_at)
FROM structure_changes ch
WHERE ch.id = touched.change_id AND ch.state = 'applied' AND touched.state IS NULL;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'structure_change_crews_settled_check') THEN
        ALTER TABLE structure_change_crews ADD CONSTRAINT structure_change_crews_settled_check
            CHECK (COALESCE(state IN ('applied', 'replaced'), false) = (settled_at IS NOT NULL));
    END IF;
END $$;

CREATE UNIQUE INDEX IF NOT EXISTS ux_structure_change_crews_waiting
    ON structure_change_crews (crew_id)
    WHERE state = 'waiting';

-- One row per place that was asked. A place follows its lineage, so the answer survives a handoff.
CREATE TABLE IF NOT EXISTS structure_change_seats (
    change_id       BIGINT NOT NULL,
    crew_id         BIGINT NOT NULL,
    hold_id         BIGINT NOT NULL REFERENCES seat_holds(id),
    seat_key        TEXT NOT NULL CHECK (length(seat_key) BETWEEN 1 AND 40),
    asked_at        TIMESTAMPTZ NOT NULL,
    ready_at        TIMESTAMPTZ,
    said_by_session BIGINT REFERENCES sessions(id),
    PRIMARY KEY (change_id, crew_id, hold_id),
    CHECK (ready_at IS NOT NULL OR said_by_session IS NULL),
    FOREIGN KEY (change_id, crew_id) REFERENCES structure_change_crews (change_id, crew_id)
);

CREATE INDEX IF NOT EXISTS ix_structure_change_seats_hold
    ON structure_change_seats (hold_id);

CREATE INDEX IF NOT EXISTS ix_structure_change_seats_said_by
    ON structure_change_seats (said_by_session)
    WHERE said_by_session IS NOT NULL;

-- Set when the seat of a place left the plan: its session is being stopped, and the place
-- counts until the stop is confirmed.
ALTER TABLE seat_holds
    ADD COLUMN IF NOT EXISTS stops_since TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS ix_seat_holds_stopping
    ON seat_holds (crew_id)
    WHERE stops_since IS NOT NULL AND ended_at IS NULL;
