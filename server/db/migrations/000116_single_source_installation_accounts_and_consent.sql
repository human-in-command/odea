-- One source of truth for installation accounts, declared models and typed
-- installation flags (launch consent, parallel accounts) (#2913, lot 2).
-- Additive, idempotent, single-transaction safe. The retired
-- installations.tool_account_id column stays until a major version.
--
-- The legacy importer and PostgreSQL tests run this file again after they
-- write rows the old way (postgres.ConsolidateRetiredColumns).

-- 1. installation_accounts.is_default replaces installations.tool_account_id as
--    the owner of an installation's primary account link.
ALTER TABLE installation_accounts
    ADD COLUMN IF NOT EXISTS is_default BOOLEAN NOT NULL DEFAULT FALSE;

CREATE UNIQUE INDEX IF NOT EXISTS ux_installation_accounts_default
    ON installation_accounts (installation_id) WHERE is_default;

INSERT INTO installation_accounts (installation_id, tool_account_id, models, measured_at)
SELECT i.id,
       i.tool_account_id,
       CASE WHEN jsonb_typeof(i.capabilities->'models') = 'array' THEN i.capabilities->'models' END,
       i.measured_at
FROM installations i
WHERE i.tool_account_id IS NOT NULL
ON CONFLICT (installation_id, tool_account_id) DO NOTHING;

UPDATE installation_accounts ia
SET models = i.capabilities->'models'
FROM installations i
WHERE ia.installation_id = i.id
  AND ia.models IS NULL
  AND jsonb_typeof(i.capabilities->'models') = 'array'
  AND (SELECT count(*) FROM installation_accounts other WHERE other.installation_id = i.id) = 1;

UPDATE installation_accounts ia
SET is_default = TRUE
FROM installations i
WHERE ia.installation_id = i.id
  AND ia.tool_account_id = i.tool_account_id
  AND NOT EXISTS (
      SELECT 1 FROM installation_accounts d
      WHERE d.installation_id = i.id AND d.is_default
  );

-- The link moved: emptied so that running this again cannot revive a detached
-- or ended account, and deleting a merged tool_accounts row cannot trip the FK.
UPDATE installations
SET tool_account_id = NULL
WHERE tool_account_id IS NOT NULL;

-- 2. Typed launch consent columns on installations replace
--    installations.capabilities->'launch_consent'.
ALTER TABLE installations
    ADD COLUMN IF NOT EXISTS launch_consent_kind TEXT,
    ADD COLUMN IF NOT EXISTS launch_consent_state TEXT;

DO $$
BEGIN
    ALTER TABLE installations ADD CONSTRAINT installations_launch_consent_kind_check
        CHECK (launch_consent_kind IS NULL OR launch_consent_kind IN ('unprompted_actions'));
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

DO $$
BEGIN
    ALTER TABLE installations ADD CONSTRAINT installations_launch_consent_state_check
        CHECK (launch_consent_state IS NULL OR launch_consent_state IN ('required', 'given'));
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

DO $$
BEGIN
    ALTER TABLE installations ADD CONSTRAINT installations_launch_consent_pair_check
        CHECK ((launch_consent_kind IS NULL) = (launch_consent_state IS NULL));
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

UPDATE installations
SET launch_consent_kind = capabilities->'launch_consent'->>'kind',
    launch_consent_state = capabilities->'launch_consent'->>'state'
WHERE launch_consent_kind IS NULL
  AND launch_consent_state IS NULL
  AND jsonb_typeof(capabilities->'launch_consent') = 'object'
  AND capabilities->'launch_consent'->>'kind' IN ('unprompted_actions')
  AND capabilities->'launch_consent'->>'state' IN ('required', 'given');

UPDATE installations
SET capabilities = capabilities - 'launch_consent'
WHERE jsonb_typeof(capabilities) = 'object'
  AND capabilities ? 'launch_consent';

-- 3. Typed parallel_accounts flag on installations replaces SQL JSONB
--    projections of installations.capabilities->'parallel_accounts'.
ALTER TABLE installations
    ADD COLUMN IF NOT EXISTS parallel_accounts BOOLEAN;

UPDATE installations
SET parallel_accounts = (capabilities->>'parallel_accounts')::boolean
WHERE parallel_accounts IS NULL
  AND jsonb_typeof(capabilities->'parallel_accounts') = 'boolean';
