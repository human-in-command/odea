-- An effort change spends an approval message, like a launch or a handoff.
-- Additive migration: single-transaction safe, idempotent, no CONCURRENTLY.

ALTER TABLE max_level_approvals DROP CONSTRAINT IF EXISTS max_level_approvals_purpose_check;
ALTER TABLE max_level_approvals ADD CONSTRAINT max_level_approvals_purpose_check
    CHECK (purpose IN ('spawn', 'handoff', 'effort'));
