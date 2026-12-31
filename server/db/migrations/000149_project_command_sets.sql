CREATE TABLE IF NOT EXISTS project_command_sets (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    machine_id     BIGINT NOT NULL REFERENCES machines(id) ON DELETE CASCADE,
    owner_user_id  BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    project        TEXT NOT NULL,
    folder         TEXT NOT NULL,
    fingerprint    TEXT NOT NULL CHECK (length(fingerprint) = 64),
    commands       TEXT NOT NULL,
    content_key_id TEXT CHECK (content_key_id IS NULL OR length(btrim(content_key_id)) BETWEEN 1 AND 64),
    lapsed         BOOLEAN NOT NULL DEFAULT FALSE,
    approved_at    TIMESTAMPTZ,
    approved_by    TEXT,
    seen_at        TIMESTAMPTZ NOT NULL,
    CHECK (approved_at IS NULL OR NOT lapsed)
);

CREATE UNIQUE INDEX IF NOT EXISTS ux_project_command_sets_folder
    ON project_command_sets (machine_id, folder);
