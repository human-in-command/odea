-- Catch-up backfill for unbound sessions (tool_account_id IS NULL), touching
-- only unambiguous cases:
--   1. Exact (case-insensitive) model match in installation_accounts.models
--      on the session's installation where exactly one account declares it.
--   2. Explicit "<provider>/..." prefix (excluding "account:*") matching a
--      single tool_account of that provider on the installation, or (when the
--      model/binding is historical) a single tool_account of that provider
--      owned by the same user.
--   3. Single-account installation fallback (from installation_accounts, or
--      legacy installations.tool_account_id when no installation_accounts rows
--      exist) when no unmatched provider prefix is present.
-- Already-bound sessions, human sessions, multi-account sessions without a
-- matching concrete model, and ambiguous cases (2+ matching accounts) are left
-- untouched.
-- Additive migration: single-transaction safe, idempotent, no CONCURRENTLY.

WITH unbound_sessions AS (
    SELECT s.id AS session_id,
           s.spawn_action_id,
           m.owner_user_id,
           COALESCE(
               s.installation_id,
               sa.target_installation_id,
               (SELECT i.id
                FROM installations i
                WHERE i.machine_id = a.machine_id
                  AND lower(btrim(i.tool)) = lower(btrim(COALESCE(
                          NULLIF(btrim(sa.parameters->>'tool'), ''),
                          NULLIF(btrim(s.adapter), ''),
                          a.agent_type,
                          ''
                      )))
                ORDER BY i.id ASC
                LIMIT 1)
           ) AS resolved_installation_id,
           lower(btrim(COALESCE(
               NULLIF(btrim(s.model), ''),
               NULLIF(btrim(sa.parameters->>'model'), ''),
               ''
           ))) AS eff_model
    FROM sessions s
    JOIN agents a ON a.id = s.agent_id
    JOIN machines m ON m.id = a.machine_id
    LEFT JOIN actions sa ON sa.id = s.spawn_action_id
    WHERE s.tool_account_id IS NULL
      AND lower(btrim(COALESCE(a.agent_type, ''))) NOT IN ('human', 'humain')
),
session_models AS (
    SELECT session_id,
           spawn_action_id,
           owner_user_id,
           resolved_installation_id,
           eff_model,
           (eff_model <> '' AND eff_model NOT IN ('auto', 'default')) AS has_concrete_model,
           CASE
               WHEN eff_model <> ''
                AND eff_model NOT IN ('auto', 'default')
                AND position('/' IN eff_model) > 1
                AND split_part(eff_model, '/', 1) NOT LIKE 'account:%'
               THEN split_part(eff_model, '/', 1)
               ELSE ''
           END AS model_prefix
    FROM unbound_sessions
),
inst_accounts AS (
    SELECT ia.installation_id, ia.tool_account_id, ta.provider
    FROM installation_accounts ia
    JOIN tool_accounts ta ON ta.id = ia.tool_account_id
    UNION
    SELECT i.id AS installation_id, i.tool_account_id, ta.provider
    FROM installations i
    JOIN tool_accounts ta ON ta.id = i.tool_account_id
    WHERE i.tool_account_id IS NOT NULL
      AND NOT EXISTS (
          SELECT 1 FROM installation_accounts ia WHERE ia.installation_id = i.id
      )
),
single_inst_account AS (
    SELECT installation_id,
           MIN(tool_account_id) AS account_id
    FROM inst_accounts
    GROUP BY installation_id
    HAVING COUNT(DISTINCT tool_account_id) = 1
),
ia_models AS (
    SELECT ia.installation_id,
           ia.tool_account_id,
           lower(btrim(
               CASE jsonb_typeof(elem)
                   WHEN 'string' THEN elem #>> '{}'
                   WHEN 'object' THEN COALESCE(elem->>'id', '')
                   ELSE ''
               END
           )) AS model_id
    FROM installation_accounts ia
    CROSS JOIN LATERAL jsonb_array_elements(
        CASE WHEN ia.models IS NOT NULL AND jsonb_typeof(ia.models) = 'array'
             THEN ia.models
             ELSE '[]'::jsonb
        END
    ) AS elem
),
direct_match AS (
    SELECT sm.session_id,
           CASE WHEN COUNT(DISTINCT im.tool_account_id) = 1
                THEN MIN(im.tool_account_id)
           END AS account_id,
           COUNT(DISTINCT im.tool_account_id) AS match_count
    FROM session_models sm
    JOIN ia_models im
      ON im.installation_id = sm.resolved_installation_id
     AND im.model_id = sm.eff_model
    WHERE sm.resolved_installation_id IS NOT NULL
      AND sm.has_concrete_model
    GROUP BY sm.session_id
),
inst_prefix_match AS (
    SELECT sm.session_id,
           CASE WHEN COUNT(DISTINCT ia.tool_account_id) = 1
                THEN MIN(ia.tool_account_id)
           END AS account_id,
           COUNT(DISTINCT ia.tool_account_id) AS match_count
    FROM session_models sm
    JOIN inst_accounts ia ON ia.installation_id = sm.resolved_installation_id
    WHERE sm.resolved_installation_id IS NOT NULL
      AND sm.model_prefix <> ''
      AND lower(btrim(ia.provider)) = sm.model_prefix
    GROUP BY sm.session_id
),
owner_prefix_match AS (
    SELECT sm.session_id,
           CASE WHEN COUNT(DISTINCT ta.id) = 1
                THEN MIN(ta.id)
           END AS account_id,
           COUNT(DISTINCT ta.id) AS match_count
    FROM session_models sm
    JOIN tool_accounts ta
      ON ta.owner_user_id = sm.owner_user_id
     AND lower(btrim(ta.provider)) = sm.model_prefix
    WHERE sm.model_prefix <> ''
    GROUP BY sm.session_id
),
resolved_sessions AS (
    SELECT sm.session_id,
           sm.spawn_action_id,
           sm.resolved_installation_id,
           CASE
               WHEN dm.match_count > 1 THEN NULL
               WHEN dm.match_count = 1 THEN dm.account_id
               WHEN ipm.match_count > 1 THEN NULL
               WHEN ipm.match_count = 1 THEN ipm.account_id
               WHEN opm.match_count > 1 THEN NULL
               WHEN opm.match_count = 1 THEN opm.account_id
               WHEN sm.model_prefix = '' AND sia.account_id IS NOT NULL THEN sia.account_id
               ELSE NULL
           END AS target_account_id
    FROM session_models sm
    LEFT JOIN direct_match dm ON dm.session_id = sm.session_id
    LEFT JOIN inst_prefix_match ipm ON ipm.session_id = sm.session_id
    LEFT JOIN owner_prefix_match opm ON opm.session_id = sm.session_id
    LEFT JOIN single_inst_account sia ON sia.installation_id = sm.resolved_installation_id
),
updated_sessions AS (
    UPDATE sessions s
    SET tool_account_id = rs.target_account_id,
        installation_id = COALESCE(s.installation_id, rs.resolved_installation_id)
    FROM resolved_sessions rs
    WHERE s.id = rs.session_id
      AND rs.target_account_id IS NOT NULL
      AND s.tool_account_id IS NULL
    RETURNING rs.spawn_action_id, rs.target_account_id
)
UPDATE actions a
SET target_tool_account_id = us.target_account_id
FROM updated_sessions us
WHERE a.id = us.spawn_action_id
  AND us.spawn_action_id IS NOT NULL
  AND a.target_tool_account_id IS NULL;
