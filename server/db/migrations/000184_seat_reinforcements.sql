-- Automatic seat reinforcement launches and one-time overload alerts (#3517).
-- Additive, idempotent, single transaction. No existing row is read or changed.

CREATE TABLE IF NOT EXISTS crew_launches (
    action_id          BIGINT PRIMARY KEY REFERENCES actions(id),
    crew_id            BIGINT NOT NULL REFERENCES crews(id),
    structure_id       BIGINT NOT NULL,
    version_number     INTEGER NOT NULL,
    plan_object        TEXT NOT NULL,
    plan_key           TEXT NOT NULL,
    plan_constraint    TEXT NOT NULL,
    calling_request_id BIGINT REFERENCES messages(id),
    CONSTRAINT chk_crew_launches_plan_object CHECK (plan_object IN ('seat', 'thread', 'template')),
    CONSTRAINT chk_crew_launches_plan_key CHECK (length(plan_key) BETWEEN 1 AND 40),
    CONSTRAINT chk_crew_launches_plan_constraint CHECK (length(plan_constraint) BETWEEN 1 AND 40),
    FOREIGN KEY (structure_id, version_number) REFERENCES structure_versions (structure_id, number)
);

CREATE INDEX IF NOT EXISTS ix_crew_launches_crew
    ON crew_launches (crew_id);

CREATE INDEX IF NOT EXISTS ix_crew_launches_version
    ON crew_launches (structure_id, version_number);

CREATE INDEX IF NOT EXISTS ix_crew_launches_calling_request
    ON crew_launches (calling_request_id)
    WHERE calling_request_id IS NOT NULL;

ALTER TABLE seat_holds
    ADD COLUMN IF NOT EXISTS idle_since TIMESTAMPTZ;

CREATE TABLE IF NOT EXISTS seat_reinforcement_alerts (
    crew_id         BIGINT NOT NULL REFERENCES crews(id) ON DELETE CASCADE,
    seat_key        TEXT NOT NULL,
    reason          TEXT NOT NULL,
    told_at         TIMESTAMPTZ NOT NULL,
    told_session_id BIGINT REFERENCES sessions(id),
    last_request_id BIGINT REFERENCES messages(id),
    PRIMARY KEY (crew_id, seat_key),
    CONSTRAINT chk_seat_reinforcement_alerts_seat_key CHECK (length(seat_key) BETWEEN 1 AND 40),
    CONSTRAINT chk_seat_reinforcement_alerts_reason CHECK (reason IN ('no_place', 'no_agent', 'observed'))
);
