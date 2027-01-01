-- Structures, their numbered versions, the crews that follow them and the places
-- held in their seats (#394, ADR 0006).
-- Additive, idempotent, single transaction. No existing row is read or changed.

CREATE TABLE IF NOT EXISTS structures (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    owner_user_id  BIGINT NOT NULL REFERENCES users(id),
    name           TEXT NOT NULL,
    purpose        TEXT NOT NULL,
    content_key_id TEXT CHECK (content_key_id IS NULL OR length(btrim(content_key_id)) BETWEEN 1 AND 64),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS ix_structures_owner
    ON structures (owner_user_id);

-- A version is a draft until validated_at is set. Its plan is never rewritten:
-- a change is another version.
CREATE TABLE IF NOT EXISTS structure_versions (
    id                BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    structure_id      BIGINT NOT NULL REFERENCES structures(id),
    number            INTEGER NOT NULL CHECK (number > 0),
    plan              TEXT NOT NULL,
    reason            TEXT,
    content_key_id    TEXT CHECK (content_key_id IS NULL OR length(btrim(content_key_id)) BETWEEN 1 AND 64),
    author_session_id BIGINT REFERENCES sessions(id),
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    validated_at      TIMESTAMPTZ,
    UNIQUE (structure_id, number)
);

CREATE INDEX IF NOT EXISTS ix_structure_versions_author
    ON structure_versions (author_session_id)
    WHERE author_session_id IS NOT NULL;

-- The default document of a key named by the plan. Erasing the document leaves
-- the key without a default, as in a plan copied from elsewhere.
CREATE TABLE IF NOT EXISTS structure_version_documents (
    version_id   BIGINT NOT NULL REFERENCES structure_versions(id),
    document_key TEXT NOT NULL CHECK (length(document_key) BETWEEN 1 AND 40),
    document_id  BIGINT NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
    PRIMARY KEY (version_id, document_key)
);

CREATE INDEX IF NOT EXISTS ix_structure_version_documents_document
    ON structure_version_documents (document_id);

CREATE TABLE IF NOT EXISTS structure_positions (
    structure_id BIGINT NOT NULL REFERENCES structures(id),
    block_kind   TEXT NOT NULL CHECK (block_kind IN ('seat', 'thread')),
    block_key    TEXT NOT NULL CHECK (length(block_key) BETWEEN 1 AND 40),
    x            DOUBLE PRECISION NOT NULL CHECK (x > '-Infinity' AND x < 'Infinity'),
    y            DOUBLE PRECISION NOT NULL CHECK (y > '-Infinity' AND y < 'Infinity'),
    PRIMARY KEY (structure_id, block_kind, block_key)
);

CREATE TABLE IF NOT EXISTS crews (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    structure_id   BIGINT NOT NULL,
    version_number INTEGER NOT NULL,
    repository_id  BIGINT REFERENCES repositories(id),
    name           TEXT NOT NULL,
    content_key_id TEXT CHECK (content_key_id IS NULL OR length(btrim(content_key_id)) BETWEEN 1 AND 64),
    mode           TEXT NOT NULL CHECK (mode IN ('observe', 'block')),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    FOREIGN KEY (structure_id, version_number) REFERENCES structure_versions (structure_id, number)
);

CREATE INDEX IF NOT EXISTS ix_crews_structure_version
    ON crews (structure_id, version_number);

CREATE INDEX IF NOT EXISTS ix_crews_repository
    ON crews (repository_id)
    WHERE repository_id IS NOT NULL;

-- A place in a seat. A launch reserves it by its action, before any session exists;
-- the place then belongs to the lineage of the session that arrives.
CREATE TABLE IF NOT EXISTS seat_holds (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    crew_id    BIGINT NOT NULL REFERENCES crews(id),
    seat_key   TEXT NOT NULL CHECK (length(seat_key) BETWEEN 1 AND 40),
    lineage_id BIGINT REFERENCES session_lineages(id),
    action_id  BIGINT REFERENCES actions(id),
    started_at TIMESTAMPTZ NOT NULL,
    ended_at   TIMESTAMPTZ,
    end_reason TEXT CHECK (end_reason IN ('stopped', 'ended_by_itself', 'expired', 'machine_revoked',
                   'freed_by_owner', 'launch_failed', 'handoff_abandoned', 'handoff_merged')),
    CHECK (lineage_id IS NOT NULL OR action_id IS NOT NULL),
    CHECK ((ended_at IS NULL) = (end_reason IS NULL))
);

-- A session holds one seat at most, and a launch reserves one place at most.
CREATE UNIQUE INDEX IF NOT EXISTS ux_seat_holds_open_lineage
    ON seat_holds (lineage_id)
    WHERE ended_at IS NULL;

CREATE UNIQUE INDEX IF NOT EXISTS ux_seat_holds_open_action
    ON seat_holds (action_id)
    WHERE ended_at IS NULL;

CREATE INDEX IF NOT EXISTS ix_seat_holds_open_seat
    ON seat_holds (crew_id, seat_key)
    WHERE ended_at IS NULL;

CREATE INDEX IF NOT EXISTS ix_seat_holds_crew
    ON seat_holds (crew_id);

CREATE INDEX IF NOT EXISTS ix_seat_holds_lineage
    ON seat_holds (lineage_id);

CREATE INDEX IF NOT EXISTS ix_seat_holds_action
    ON seat_holds (action_id)
    WHERE action_id IS NOT NULL;

-- Several paths end a launch. Whichever does, a place still waiting for its session is freed.
CREATE OR REPLACE FUNCTION fn_actions_end_seat_reservation()
RETURNS TRIGGER AS $$
BEGIN
    UPDATE seat_holds
    SET ended_at = COALESCE(NEW.finished_at, now()), end_reason = 'launch_failed'
    WHERE action_id = NEW.id AND lineage_id IS NULL AND ended_at IS NULL;
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_actions_end_seat_reservation ON actions;
CREATE TRIGGER trg_actions_end_seat_reservation
    AFTER UPDATE OF state ON actions
    FOR EACH ROW
    WHEN (NEW.state IN ('failed', 'rejected', 'cancelled') AND OLD.state IS DISTINCT FROM NEW.state)
    EXECUTE FUNCTION fn_actions_end_seat_reservation();
