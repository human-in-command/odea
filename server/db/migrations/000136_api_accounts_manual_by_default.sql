-- API-key subscriptions start in Manual mode (#3248): the automatic pick used to leave
-- them out by type, so those with no choice yet keep that behaviour until the owner
-- switches them to Auto. A choice already made is left alone.
-- Additive migration: single-transaction safe, idempotent, no CONCURRENTLY.

INSERT INTO tool_account_choices (tool_account_id, kind, state, decided_by)
SELECT id, 'manual_only', 'confirmed', 'odea'
FROM tool_accounts
WHERE lower(btrim(type)) = 'api'
ON CONFLICT (tool_account_id, kind) DO NOTHING;
