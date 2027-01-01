-- A change that an agent may not make alone waits for the owner, as a row of the history: its
-- state, the version the crews followed when it was asked, and the crew it would install (#1852).
-- The answer of the owner has its own row: its reason is written later than the reason of the
-- agent, and a row has one encryption key.
-- Additive, idempotent, single transaction. Existing changes were all applied.

ALTER TABLE structure_changes
    ADD COLUMN IF NOT EXISTS state TEXT NOT NULL DEFAULT 'applied'
        CONSTRAINT structure_changes_state_check CHECK (state IN ('applied', 'pending', 'refused', 'closed', 'outdated')),
    ADD COLUMN IF NOT EXISTS base_version_number INTEGER,
    ADD COLUMN IF NOT EXISTS crew_name TEXT,
    ADD COLUMN IF NOT EXISTS crew_repository_id BIGINT REFERENCES repositories(id),
    ADD COLUMN IF NOT EXISTS crew_mode TEXT
        CONSTRAINT structure_changes_crew_mode_check CHECK (crew_mode IN ('observe', 'block')),
    ADD COLUMN IF NOT EXISTS closed_at TIMESTAMPTZ;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'structure_changes_base_version_fk') THEN
        ALTER TABLE structure_changes ADD CONSTRAINT structure_changes_base_version_fk
            FOREIGN KEY (structure_id, base_version_number) REFERENCES structure_versions (structure_id, number);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'structure_changes_closed_check') THEN
        ALTER TABLE structure_changes ADD CONSTRAINT structure_changes_closed_check
            CHECK (CASE state WHEN 'pending' THEN closed_at IS NULL WHEN 'applied' THEN true ELSE closed_at IS NOT NULL END);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'structure_changes_crew_check') THEN
        ALTER TABLE structure_changes ADD CONSTRAINT structure_changes_crew_check
            CHECK ((crew_name IS NULL) = (crew_mode IS NULL) AND (crew_repository_id IS NULL OR crew_name IS NOT NULL));
    END IF;
END $$;

-- One change of a draft or validation waits per structure, and one installation per structure
-- and repository. Two requests on one crew are kept apart by the lock on that crew.
CREATE UNIQUE INDEX IF NOT EXISTS ux_structure_changes_pending_version
    ON structure_changes (structure_id)
    WHERE state = 'pending' AND gesture IN ('edit_draft', 'validate');

CREATE UNIQUE INDEX IF NOT EXISTS ux_structure_changes_pending_install
    ON structure_changes (structure_id, COALESCE(crew_repository_id, 0))
    WHERE state = 'pending' AND gesture = 'install';

CREATE INDEX IF NOT EXISTS ix_structure_changes_pending
    ON structure_changes (id)
    WHERE state = 'pending';

CREATE INDEX IF NOT EXISTS ix_structure_changes_repository
    ON structure_changes (crew_repository_id)
    WHERE crew_repository_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS structure_change_answers (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    change_id      BIGINT NOT NULL UNIQUE REFERENCES structure_changes(id),
    answered_by    BIGINT NOT NULL REFERENCES users(id),
    reason         TEXT,
    content_key_id TEXT CHECK (content_key_id IS NULL OR length(btrim(content_key_id)) BETWEEN 1 AND 64),
    answered_at    TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS ix_structure_change_answers_user
    ON structure_change_answers (answered_by);
