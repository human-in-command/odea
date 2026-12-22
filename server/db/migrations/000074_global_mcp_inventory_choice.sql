-- Allow per-machine global MCP allowlist decisions ('global_mcp') in
-- inventory_choices. Names only; for this kind the state stays restricted to
-- 'confirmed' or 'excluded' (the state check is restated explicitly below).
-- Additive migration: single-transaction safe and idempotent.

ALTER TABLE inventory_choices
    DROP CONSTRAINT IF EXISTS inventory_choices_kind_check;

ALTER TABLE inventory_choices
    ADD CONSTRAINT inventory_choices_kind_check
    CHECK (kind IN ('tool', 'root', 'tool_account', 'repository', 'trusted_root', 'repository_zdr', 'global_mcp'));

ALTER TABLE inventory_choices
    DROP CONSTRAINT IF EXISTS inventory_choices_state_check;

ALTER TABLE inventory_choices
    ADD CONSTRAINT inventory_choices_state_check
    CHECK (state IN ('confirmed', 'excluded') OR (kind = 'repository' AND state = 'detected'));
