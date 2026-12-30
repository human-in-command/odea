-- Where a project keeps its lasting decisions and tasks, as free text on the
-- sheet version (#1796). Existing versions read as empty.
-- Additive migration: single-transaction safe and idempotent.

ALTER TABLE repository_sheet_versions
    ADD COLUMN IF NOT EXISTS lasting_knowledge TEXT NOT NULL DEFAULT '';
