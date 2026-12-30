-- Administration journal (#2591): the four keys of audit_log.details the
-- journal reads and joins on become typed columns, computed by the database.
-- An identifier is converted only from a whole JSON number, so an old malformed
-- row cannot stop the upgrade.
-- Additive migration: single-transaction safe and idempotent.
-- To go back: drop the four columns.

ALTER TABLE audit_log ADD COLUMN IF NOT EXISTS details_login TEXT
    GENERATED ALWAYS AS (details->>'login') STORED;
ALTER TABLE audit_log ADD COLUMN IF NOT EXISTS details_name TEXT
    GENERATED ALWAYS AS (details->>'name') STORED;
ALTER TABLE audit_log ADD COLUMN IF NOT EXISTS details_team_id BIGINT
    GENERATED ALWAYS AS (CASE WHEN jsonb_typeof(details->'team_id') = 'number'
        AND details->>'team_id' ~ '^[0-9]{1,18}$' THEN (details->>'team_id')::bigint END) STORED;
ALTER TABLE audit_log ADD COLUMN IF NOT EXISTS details_organization_id BIGINT
    GENERATED ALWAYS AS (CASE WHEN jsonb_typeof(details->'organization_id') = 'number'
        AND details->>'organization_id' ~ '^[0-9]{1,18}$' THEN (details->>'organization_id')::bigint END) STORED;
