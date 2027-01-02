-- Side-by-side major versions per coding-tool installation and human active-major selection (#2322).
-- Additive, idempotent, single transaction.

ALTER TABLE installations
    ADD COLUMN IF NOT EXISTS selected_major TEXT,
    ADD COLUMN IF NOT EXISTS selected_major_by TEXT,
    ADD COLUMN IF NOT EXISTS selected_major_at TIMESTAMPTZ;

CREATE TABLE IF NOT EXISTS installation_majors (
    installation_id    BIGINT NOT NULL REFERENCES installations(id) ON DELETE CASCADE,
    version_major      TEXT NOT NULL,
    version            TEXT NOT NULL,
    compat_status      TEXT NOT NULL DEFAULT 'unknown',
    tested_min_version TEXT,
    tested_max_version TEXT,
    untested_major     BOOLEAN NOT NULL DEFAULT FALSE,
    is_default         BOOLEAN NOT NULL DEFAULT FALSE,
    detected_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (installation_id, version_major)
);
