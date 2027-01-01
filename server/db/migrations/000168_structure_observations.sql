-- What the structure of a crew would have answered to each gesture that touched it: the
-- gesture, the answer and who asked, never the text of a message (#1859, ADR 0006).
-- Additive, idempotent, single transaction. No existing row is read or changed.

CREATE TABLE IF NOT EXISTS structure_observations (
    id                BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    crew_id           BIGINT NOT NULL REFERENCES crews(id),
    structure_id      BIGINT NOT NULL,
    version_number    INTEGER NOT NULL,
    gesture           TEXT NOT NULL CHECK (gesture IN ('open_thread', 'enter_thread', 'leave_thread', 'launch_session',
                          'question_owner', 'close_thread', 'wake', 'rename_thread', 'reopen_thread', 'change_level',
                          'reply', 'alert_above')),
    verdict           TEXT NOT NULL CHECK (verdict IN ('yes', 'agreement', 'no')),
    reason            TEXT NOT NULL CHECK (reason IN ('foreseen', 'never_refused', 'not_foreseen', 'forbidden',
                          'limit_reached', 'outside', 'crew_paused')),
    seat_constraint   TEXT,
    thread_constraint TEXT,
    author_party      TEXT NOT NULL CHECK (author_party IN ('seat', 'owner', 'owner_agents', 'outside')),
    author_seat_key   TEXT CHECK (length(author_seat_key) BETWEEN 1 AND 40),
    author_lineage_id BIGINT REFERENCES session_lineages(id) ON DELETE SET NULL,
    thread_id         BIGINT REFERENCES threads(id) ON DELETE SET NULL,
    created_at        TIMESTAMPTZ NOT NULL,
    CHECK (num_nonnulls(seat_constraint, thread_constraint) <= 1),
    FOREIGN KEY (structure_id, version_number) REFERENCES structure_versions (structure_id, number)
);

CREATE INDEX IF NOT EXISTS ix_structure_observations_crew
    ON structure_observations (crew_id, created_at);

CREATE INDEX IF NOT EXISTS ix_structure_observations_version
    ON structure_observations (structure_id, version_number);

CREATE INDEX IF NOT EXISTS ix_structure_observations_lineage
    ON structure_observations (author_lineage_id)
    WHERE author_lineage_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS ix_structure_observations_thread
    ON structure_observations (thread_id)
    WHERE thread_id IS NOT NULL;

-- A crew's open threads are found from the session that opened each of them.
CREATE INDEX IF NOT EXISTS ix_threads_open_created_session
    ON threads (created_session)
    WHERE state = 'open' AND created_session IS NOT NULL;
