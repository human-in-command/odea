-- What changed on a structure and on the crews that follow it: who, when, why, and the
-- versions and modes before and after. A removed crew keeps its row and its history (#1852).
-- Additive, idempotent, single transaction. No existing row is read or changed.

ALTER TABLE crews
    ADD COLUMN IF NOT EXISTS removed_at TIMESTAMPTZ;

CREATE TABLE IF NOT EXISTS structure_changes (
    id                BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    structure_id      BIGINT NOT NULL,
    version_number    INTEGER NOT NULL,
    gesture           TEXT NOT NULL CHECK (gesture IN ('install', 'edit_draft', 'validate', 'replace', 'remove', 'switch_mode')),
    author_session_id BIGINT REFERENCES sessions(id),
    reason            TEXT,
    content_key_id    TEXT CHECK (content_key_id IS NULL OR length(btrim(content_key_id)) BETWEEN 1 AND 64),
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    FOREIGN KEY (structure_id, version_number) REFERENCES structure_versions (structure_id, number)
);

CREATE INDEX IF NOT EXISTS ix_structure_changes_structure
    ON structure_changes (structure_id, version_number);

CREATE INDEX IF NOT EXISTS ix_structure_changes_author
    ON structure_changes (author_session_id)
    WHERE author_session_id IS NOT NULL;

-- The crews a change touched, with what each followed just before. A crew that was
-- installed by the change followed nothing.
CREATE TABLE IF NOT EXISTS structure_change_crews (
    change_id             BIGINT NOT NULL REFERENCES structure_changes(id),
    crew_id               BIGINT NOT NULL REFERENCES crews(id),
    former_structure_id   BIGINT,
    former_version_number INTEGER,
    former_mode           TEXT CHECK (former_mode IN ('observe', 'block')),
    mode                  TEXT NOT NULL CHECK (mode IN ('observe', 'block')),
    PRIMARY KEY (change_id, crew_id),
    CHECK (num_nonnulls(former_structure_id, former_version_number, former_mode) IN (0, 3)),
    FOREIGN KEY (former_structure_id, former_version_number) REFERENCES structure_versions (structure_id, number)
);

CREATE INDEX IF NOT EXISTS ix_structure_change_crews_crew
    ON structure_change_crews (crew_id);

CREATE INDEX IF NOT EXISTS ix_structure_change_crews_former
    ON structure_change_crews (former_structure_id, former_version_number)
    WHERE former_structure_id IS NOT NULL;
