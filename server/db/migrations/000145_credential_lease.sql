-- A turn whose API key is refused keeps its kind, 'credential' (#3299), and the last
-- probe of a key is found by its account. Additive, idempotent, single-transaction safe.

ALTER TABLE sessions DROP CONSTRAINT IF EXISTS sessions_turn_failure_kind_check;
ALTER TABLE sessions ADD CONSTRAINT sessions_turn_failure_kind_check
    CHECK (turn_failure_kind IS NULL OR turn_failure_kind IN ('other', 'model_gone', 'sign_in', 'quota', 'network', 'credential'));

CREATE INDEX IF NOT EXISTS ix_actions_credential_probe
    ON actions (target_tool_account_id, requested_at)
    WHERE type = 'odea/account.credential.probe';
