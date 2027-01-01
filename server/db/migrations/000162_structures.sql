-- Structures, their numbered versions, the crews that follow them and the places
-- held in their seats (#394, ADR 0006).
-- Additive, idempotent, single transaction. Nothing existing is read or changed.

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

CREATE TABLE IF NOT EXISTS seat_holds (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    crew_id    BIGINT NOT NULL REFERENCES crews(id),
    seat_key   TEXT NOT NULL CHECK (length(seat_key) BETWEEN 1 AND 40),
    lineage_id BIGINT NOT NULL REFERENCES session_lineages(id),
    started_at TIMESTAMPTZ NOT NULL,
    ended_at   TIMESTAMPTZ,
    end_reason TEXT CHECK (end_reason IN ('session_ended', 'handoff_abandoned', 'freed_by_owner', 'seat_removed')),
    CHECK ((ended_at IS NULL) = (end_reason IS NULL))
);

CREATE UNIQUE INDEX IF NOT EXISTS ux_seat_holds_current_lineage
    ON seat_holds (lineage_id)
    WHERE ended_at IS NULL;

CREATE INDEX IF NOT EXISTS ix_seat_holds_lineage
    ON seat_holds (lineage_id);

CREATE INDEX IF NOT EXISTS ix_seat_holds_crew_seat
    ON seat_holds (crew_id, seat_key);
