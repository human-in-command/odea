-- A request to hand the API key found on one machine to Odea (#3354): one
-- subscription, one machine, one answer, used once. The table never holds the key.
-- Additive, idempotent, single-transaction safe.
-- To go back: DROP TABLE credential_entrustments;

CREATE TABLE IF NOT EXISTS credential_entrustments (
    id                   BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    owner_user_id        BIGINT NOT NULL REFERENCES users(id),
    tool_account_id      BIGINT NOT NULL REFERENCES tool_accounts(id) ON DELETE CASCADE,
    machine_id           BIGINT NOT NULL REFERENCES machines(id) ON DELETE CASCADE,
    account_key          TEXT NOT NULL,
    stops_tools          TEXT[] NOT NULL DEFAULT '{}',
    requester_session_id BIGINT REFERENCES sessions(id) ON DELETE SET NULL,
    thread_id            BIGINT REFERENCES threads(id) ON DELETE SET NULL,
    action_id            BIGINT REFERENCES actions(id) ON DELETE SET NULL,
    state                TEXT NOT NULL DEFAULT 'pending'
                         CHECK (state IN ('pending', 'approved', 'refused', 'expired', 'done', 'failed')),
    failure              TEXT
                         CHECK (failure IS NULL OR failure IN ('fingerprint_mismatch', 'key_unreadable',
                                'insecure_address', 'subscription_changed', 'connector_failed')),
    provider_answer      TEXT CHECK (provider_answer IS NULL OR provider_answer IN ('valid', 'refused', 'exhausted')),
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at           TIMESTAMPTZ NOT NULL,
    closed_at            TIMESTAMPTZ,
    answered_by          BIGINT REFERENCES users(id),
    CHECK ((state IN ('pending', 'approved')) = (closed_at IS NULL)),
    CHECK (state NOT IN ('approved', 'done') OR answered_by IS NOT NULL),
    CHECK ((state = 'failed') = (failure IS NOT NULL))
);

CREATE UNIQUE INDEX IF NOT EXISTS ux_credential_entrustments_open
    ON credential_entrustments (tool_account_id)
    WHERE state IN ('pending', 'approved');

CREATE INDEX IF NOT EXISTS ix_credential_entrustments_open_owner
    ON credential_entrustments (owner_user_id, id)
    WHERE state IN ('pending', 'approved');

CREATE INDEX IF NOT EXISTS ix_credential_entrustments_action
    ON credential_entrustments (action_id)
    WHERE action_id IS NOT NULL;
