-- The agreement a launch was made on, kept on the action from the moment the place is
-- reserved (#3516). A retry of that launch keeps it.
-- Additive, idempotent, single transaction. No existing row is changed.

ALTER TABLE actions
    ADD COLUMN IF NOT EXISTS agreement_id BIGINT REFERENCES crew_agreements(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS ix_actions_agreement
    ON actions (agreement_id)
    WHERE agreement_id IS NOT NULL;
