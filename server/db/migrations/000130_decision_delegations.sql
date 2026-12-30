-- Decision delegations (#3148): allow an owner to entrust a named agent
-- with a closed kind of decision (starting with accept_free_tool) on one or
-- more owned machines until a bounded end date.
-- Additive, idempotent, single-transaction safe.

CREATE TABLE IF NOT EXISTS decision_delegations (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    owner_user_id BIGINT NOT NULL REFERENCES users(id),
    agent_id      BIGINT NOT NULL REFERENCES agents(id),
    kind          TEXT NOT NULL
                  CHECK (kind IN ('accept_free_tool')),
    expires_at    TIMESTAMPTZ NOT NULL,
    granted_by    BIGINT NOT NULL REFERENCES users(id),
    granted_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ,
    withdrawn_at  TIMESTAMPTZ,
    withdrawn_by  BIGINT REFERENCES users(id),
    CHECK (expires_at > granted_at),
    CHECK ((withdrawn_at IS NULL) = (withdrawn_by IS NULL))
);

CREATE INDEX IF NOT EXISTS ix_decision_delegations_owner
    ON decision_delegations (owner_user_id, granted_at DESC);

CREATE INDEX IF NOT EXISTS ix_decision_delegations_agent_active
    ON decision_delegations (agent_id, kind)
    WHERE withdrawn_at IS NULL;

CREATE TABLE IF NOT EXISTS decision_delegation_machines (
    delegation_id BIGINT NOT NULL REFERENCES decision_delegations(id) ON DELETE CASCADE,
    machine_id    BIGINT NOT NULL REFERENCES machines(id),
    PRIMARY KEY (delegation_id, machine_id)
);

CREATE INDEX IF NOT EXISTS ix_decision_delegation_machines_machine
    ON decision_delegation_machines (machine_id);
