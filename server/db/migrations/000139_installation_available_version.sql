-- The newer version a connector declares for an installation, whether it says it
-- can update the tool, and one update in progress per installation (#1809).
-- Additive migration: single-transaction safe and idempotent.
-- To go back: DROP INDEX actions_one_open_tool_update;
-- ALTER TABLE installations DROP COLUMN available_version, DROP COLUMN available_checked_at, DROP COLUMN tool_update_capable;

ALTER TABLE installations ADD COLUMN IF NOT EXISTS available_version TEXT;
ALTER TABLE installations ADD COLUMN IF NOT EXISTS available_checked_at TIMESTAMPTZ;
ALTER TABLE installations ADD COLUMN IF NOT EXISTS tool_update_capable BOOLEAN NOT NULL DEFAULT FALSE;

UPDATE installations
SET tool_update_capable = TRUE
WHERE tool_update_capable = FALSE
  AND COALESCE(capabilities->'present', '{}'::jsonb) ? 'odea/host.tool.update';

CREATE UNIQUE INDEX IF NOT EXISTS actions_one_open_tool_update
    ON actions (target_installation_id)
    WHERE type = 'odea/host.tool.update' AND state IN ('requested', 'in_progress');
