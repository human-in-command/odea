-- Major version of the installed tool, and the confirmations of a major Odea
-- was not tested with (#2322). Additive, idempotent, single transaction.

ALTER TABLE installations
    ADD COLUMN IF NOT EXISTS version_major TEXT,
    ADD COLUMN IF NOT EXISTS untested_major BOOLEAN NOT NULL DEFAULT FALSE;

CREATE TABLE IF NOT EXISTS tool_major_confirmations (
    machine_id    BIGINT NOT NULL REFERENCES machines(id) ON DELETE CASCADE,
    tool          TEXT NOT NULL,
    version_major TEXT NOT NULL,
    confirmed_by  TEXT NOT NULL,
    confirmed_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (machine_id, tool, version_major)
);
