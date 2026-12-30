-- How a subscription is reached, who keeps its credential, and whether each
-- machine can use it (#3256). Additive, idempotent, single-transaction safe.
-- tool_accounts.type keeps its values and its meaning.

ALTER TABLE tool_accounts
    ADD COLUMN IF NOT EXISTS access_mode TEXT,
    ADD COLUMN IF NOT EXISTS credential_custody TEXT,
    ADD COLUMN IF NOT EXISTS credential_state TEXT,
    ADD COLUMN IF NOT EXISTS credential_fingerprint TEXT,
    ADD COLUMN IF NOT EXISTS credential_updated_at TIMESTAMPTZ;

DO $$
BEGIN
    ALTER TABLE tool_accounts ADD CONSTRAINT tool_accounts_access_mode_check
        CHECK (access_mode IS NULL OR access_mode IN ('login', 'api_key', 'local', 'keyless'));
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

DO $$
BEGIN
    ALTER TABLE tool_accounts ADD CONSTRAINT tool_accounts_credential_custody_check
        CHECK (credential_custody IS NULL OR credential_custody IN ('odea_managed', 'external_tool', 'none'));
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

DO $$
BEGIN
    ALTER TABLE tool_accounts ADD CONSTRAINT tool_accounts_credential_state_check
        CHECK (credential_state IS NULL OR credential_state IN ('absent', 'unverified', 'valid', 'revoked_by_provider', 'exhausted'));
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

-- The stored type and key say it: a key ending in ":free", or the default account
-- of the provider served without one, has no credential; a key digest or a
-- provider without any sign-in means an API key.
UPDATE tool_accounts
SET access_mode = CASE
        WHEN type = 'local' THEN 'local'
        WHEN type = 'api' THEN 'api_key'
        WHEN lower(provider) IN ('opencode', 'kilo', 'requesty') AND lower(key) LIKE '%:free' THEN 'keyless'
        WHEN lower(provider) = 'opencode' AND lower(key) = 'opencode:default' THEN 'keyless'
        WHEN lower(key) LIKE '%:key:%' THEN 'api_key'
        WHEN lower(provider) IN ('openrouter', 'mistral', 'opencode', 'kilo', 'requesty', 'deepseek', 'groq') THEN 'api_key'
        ELSE 'login'
    END
WHERE access_mode IS NULL;

UPDATE tool_accounts
SET credential_custody = CASE WHEN access_mode IN ('local', 'keyless') THEN 'none' ELSE 'external_tool' END
WHERE credential_custody IS NULL;

UPDATE tool_accounts
SET credential_state = CASE WHEN credential_custody = 'none' THEN 'absent' ELSE 'unverified' END
WHERE credential_state IS NULL;

ALTER TABLE installation_accounts
    ADD COLUMN IF NOT EXISTS binding_origin TEXT NOT NULL DEFAULT 'connector';

DO $$
BEGIN
    ALTER TABLE installation_accounts ADD CONSTRAINT installation_accounts_binding_origin_check
        CHECK (binding_origin IN ('connector', 'odea_managed'));
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

CREATE TABLE IF NOT EXISTS machine_account_access (
    machine_id            BIGINT      NOT NULL REFERENCES machines (id) ON DELETE CASCADE,
    tool_account_id       BIGINT      NOT NULL REFERENCES tool_accounts (id) ON DELETE CASCADE,
    state                 TEXT        NOT NULL
        CHECK (state IN ('ready', 'missing', 'expired', 'refused', 'exhausted', 'offline', 'unknown')),
    reason_code           TEXT
        CHECK (reason_code IN (
            'credential_missing', 'key_refused_by_provider', 'credit_exhausted',
            'machine_not_allowed', 'machine_offline', 'no_injectable_tool',
            'local_credential_conflict', 'login_missing', 'login_expired', 'login_refused',
            'local_endpoint_offline', 'local_slots_full', 'probe_transient_error')),
    source                TEXT
        CHECK (source IN ('odea_secret', 'tool_credentials', 'env_var', 'key_file', 'local_endpoint', 'keyless')),
    local_conflict        BOOLEAN     NOT NULL DEFAULT FALSE,
    local_conflict_source TEXT
        CHECK (local_conflict_source IN ('odea_secret', 'tool_credentials', 'env_var', 'key_file', 'local_endpoint', 'keyless')),
    detail                TEXT,
    checked_at            TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (machine_id, tool_account_id),
    CONSTRAINT machine_account_access_ready_reason_check CHECK (state <> 'ready' OR reason_code IS NULL)
);

CREATE INDEX IF NOT EXISTS idx_machine_account_access_account
    ON machine_account_access (tool_account_id);
