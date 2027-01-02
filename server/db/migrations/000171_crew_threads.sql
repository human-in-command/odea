-- The threads, wake-ups and pinned documents a crew creates, each with its origin in the
-- plan, and the documents a crew names instead of the default ones (#1853, ADR 0006).
-- Additive, idempotent, single transaction. No existing row is read or changed.

-- What a crew creates has no author.
ALTER TABLE threads
    ALTER COLUMN created_by DROP NOT NULL;

ALTER TABLE wakeups
    ALTER COLUMN set_by_agent DROP NOT NULL;

-- The version is the one followed at the opening: it is written once, like the key.
-- Two columns follow the plan: reserved_to_owner, true while the owner takes part in the
-- standing thread, and left_plan_at, set when the plan no longer names it.
CREATE TABLE IF NOT EXISTS crew_threads (
    thread_id         BIGINT PRIMARY KEY REFERENCES threads(id),
    crew_id           BIGINT NOT NULL REFERENCES crews(id),
    structure_id      BIGINT NOT NULL,
    version_number    INTEGER NOT NULL,
    plan_object       TEXT NOT NULL CHECK (plan_object IN ('thread', 'template')),
    plan_key          TEXT NOT NULL CHECK (length(plan_key) BETWEEN 1 AND 40),
    opened_by_seat    TEXT CHECK (opened_by_seat IS NULL OR length(opened_by_seat) BETWEEN 1 AND 40),
    left_plan_at      TIMESTAMPTZ,
    reserved_to_owner BOOLEAN NOT NULL DEFAULT FALSE,
    CHECK (plan_object = 'template' OR opened_by_seat IS NULL),
    CHECK (plan_object = 'thread' OR (left_plan_at IS NULL AND NOT reserved_to_owner)),
    FOREIGN KEY (structure_id, version_number) REFERENCES structure_versions (structure_id, number)
);

CREATE UNIQUE INDEX IF NOT EXISTS ux_crew_threads_standing
    ON crew_threads (crew_id, plan_key)
    WHERE plan_object = 'thread' AND left_plan_at IS NULL;

CREATE INDEX IF NOT EXISTS ix_crew_threads_crew
    ON crew_threads (crew_id);

CREATE INDEX IF NOT EXISTS ix_crew_threads_version
    ON crew_threads (structure_id, version_number);

CREATE TABLE IF NOT EXISTS crew_wakeups (
    wakeup_id       BIGINT PRIMARY KEY REFERENCES wakeups(id),
    crew_id         BIGINT NOT NULL REFERENCES crews(id),
    structure_id    BIGINT NOT NULL,
    version_number  INTEGER NOT NULL,
    plan_object     TEXT NOT NULL CHECK (plan_object IN ('seat', 'thread', 'template')),
    plan_key        TEXT NOT NULL CHECK (length(plan_key) BETWEEN 1 AND 40),
    plan_constraint TEXT NOT NULL CHECK (length(plan_constraint) BETWEEN 1 AND 40),
    FOREIGN KEY (structure_id, version_number) REFERENCES structure_versions (structure_id, number)
);

CREATE INDEX IF NOT EXISTS ix_crew_wakeups_crew
    ON crew_wakeups (crew_id);

CREATE INDEX IF NOT EXISTS ix_crew_wakeups_version
    ON crew_wakeups (structure_id, version_number);

-- A pin gives no right to read, so it is not a link of deck_threads, which gives one.
CREATE TABLE IF NOT EXISTS crew_thread_pins (
    thread_id      BIGINT NOT NULL REFERENCES crew_threads(thread_id),
    document_key   TEXT NOT NULL CHECK (length(document_key) BETWEEN 1 AND 40),
    document_id    BIGINT NOT NULL REFERENCES decks(id) ON DELETE CASCADE,
    structure_id   BIGINT NOT NULL,
    version_number INTEGER NOT NULL,
    pinned_at      TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (thread_id, document_key),
    FOREIGN KEY (structure_id, version_number) REFERENCES structure_versions (structure_id, number)
);

CREATE INDEX IF NOT EXISTS ix_crew_thread_pins_document
    ON crew_thread_pins (document_id);

CREATE INDEX IF NOT EXISTS ix_crew_thread_pins_version
    ON crew_thread_pins (structure_id, version_number);

-- The document a crew names for a key, in place of the default one of the version.
CREATE TABLE IF NOT EXISTS crew_documents (
    crew_id      BIGINT NOT NULL REFERENCES crews(id),
    document_key TEXT NOT NULL CHECK (length(document_key) BETWEEN 1 AND 40),
    document_id  BIGINT NOT NULL REFERENCES decks(id) ON DELETE CASCADE,
    PRIMARY KEY (crew_id, document_key)
);

CREATE INDEX IF NOT EXISTS ix_crew_documents_document
    ON crew_documents (document_id);
