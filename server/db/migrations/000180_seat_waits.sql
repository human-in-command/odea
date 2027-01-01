-- Since when a crew waits for a seat, when that seat was reminded, and which seats were already
-- left behind on the way up (#1858). One row per request received by a seat, per agreement
-- asked, and per seat that a waiting change expects to be ready. No seat: it waits for the owner.
-- A duration is announced once per request, whoever holds it next.
-- Additive, idempotent, single transaction. No existing row is read or changed.

CREATE TABLE IF NOT EXISTS seat_waits (
    id                BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    crew_id           BIGINT NOT NULL REFERENCES crews(id),
    request_status_id BIGINT REFERENCES request_statuses(id) ON DELETE CASCADE,
    agreement_id      BIGINT REFERENCES crew_agreements(id) ON DELETE CASCADE,
    change_id         BIGINT,
    ready_seat_key    TEXT CHECK (length(ready_seat_key) BETWEEN 1 AND 40),
    seat_key          TEXT CHECK (length(seat_key) BETWEEN 1 AND 40),
    asked_at          TIMESTAMPTZ NOT NULL,
    reminded_at       TIMESTAMPTZ,
    has_announced     BOOLEAN NOT NULL DEFAULT FALSE,
    left_seats        TEXT[] NOT NULL DEFAULT '{}',
    told_lineages     BIGINT[] NOT NULL DEFAULT '{}',
    CHECK (num_nonnulls(request_status_id, agreement_id, change_id) = 1),
    CHECK ((change_id IS NULL) = (ready_seat_key IS NULL)),
    FOREIGN KEY (change_id, crew_id) REFERENCES structure_change_crews (change_id, crew_id)
);

CREATE INDEX IF NOT EXISTS ix_seat_waits_crew
    ON seat_waits (crew_id);

CREATE UNIQUE INDEX IF NOT EXISTS ux_seat_waits_request
    ON seat_waits (request_status_id)
    WHERE request_status_id IS NOT NULL;

CREATE UNIQUE INDEX IF NOT EXISTS ux_seat_waits_agreement
    ON seat_waits (agreement_id)
    WHERE agreement_id IS NOT NULL;

CREATE UNIQUE INDEX IF NOT EXISTS ux_seat_waits_ready
    ON seat_waits (change_id, crew_id, ready_seat_key)
    WHERE change_id IS NOT NULL;
