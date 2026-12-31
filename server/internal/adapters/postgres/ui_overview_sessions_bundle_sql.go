package postgres

// Params: $1 user, $2 now, $3 pres_cut, $4 win_start, $5 all_time, $6 recent, $7 work_start, $8 buckets, $9 bucket_sec, $10 wall, $11 credit_since.
func loadOverviewSessionsBundleSQL() string {
	return `
		WITH RECURSIVE
		` + uiOverviewBundleCTEsSQL() + `
		SELECT
			` + uiOverviewBundleSessionsAndGraphSQL() + `,
			` + uiOverviewBundleWorkAndCountsSQL() + `,
			` + uiOverviewBundleSideDataSQL() + `,
			` + uiOverviewBundleProjectsSQL() + `
	`
}

func uiOverviewBundleCTEsSQL() string {
	return uiOverviewCandidateVisibleCTEsSQL() + `,
		` + uiOverviewSupersededCTE() + `,
		launcher_closure AS (
			SELECT s.id, s.code, s.relaunch_of,
			       (SELECT requester_session_id FROM actions WHERE id = s.spawn_action_id) AS spawn_parent_id
			FROM visible_sessions v
			JOIN sessions s ON s.id = v.id
			UNION
			SELECT p.id, p.code, p.relaunch_of,
			       (SELECT requester_session_id FROM actions WHERE id = p.spawn_action_id) AS spawn_parent_id
			FROM launcher_closure c
			CROSS JOIN LATERAL (VALUES (c.relaunch_of), (c.spawn_parent_id)) AS up(id)
			JOIN sessions p ON p.id = up.id
		),
		work_sessions AS (
			SELECT id FROM visible_sessions
			UNION
			SELECT lc.relaunch_of
			FROM work_sessions ws
			JOIN launcher_closure lc ON lc.id = ws.id
			WHERE lc.relaunch_of IS NOT NULL
		),
		live_sessions AS MATERIALIZED (
			SELECT v.id, v.machine_id, v.owner_user_id
			FROM visible_sessions v
			WHERE v.ended_at IS NULL
			   OR EXISTS (
			       SELECT 1 FROM handoffs hs
			       WHERE hs.session_id = v.id AND hs.state = 'hibernated'
			   )
		),
		project_owners AS MATERIALIZED (
			SELECT $1::bigint AS owner_user_id
			WHERE $1::bigint > 0
			UNION
			SELECT DISTINCT v.owner_user_id
			FROM visible_sessions v
			WHERE v.owner_user_id > 0
		)`
}

func uiOverviewBundleSessionsAndGraphSQL() string {
	return `COALESCE((
				SELECT json_agg(row_to_json(r) ORDER BY r.id ASC)
				FROM (` + uiOverviewSessionsBodySQL(true, true) + `) r
			), '[]'::json),
			COALESCE((
				SELECT json_agg(row_to_json(ln))
				FROM (
					SELECT id AS session_id, code, relaunch_of, spawn_parent_id
					FROM launcher_closure
				) ln
			), '[]'::json)`
}

func uiOverviewBundleWorkAndCountsSQL() string {
	return `COALESCE((
				SELECT json_agg(row_to_json(wb))
				FROM (
					SELECT agg.session_id,
					       COALESCE(m.owner_user_id, 0) AS owner_user_id,
					       agg.bucket,
					       agg.working_seconds,
					       agg.context_tokens,
					       agg.context_at
					FROM (
						SELECT am.session_id,
						       LEAST($8::int - 1, GREATEST(0, FLOOR(EXTRACT(EPOCH FROM (am.minute - $7::timestamptz)) / $9::double precision)::int)) AS bucket,
						       SUM(am.working_seconds)::bigint AS working_seconds,
						       (ARRAY_AGG(am.prompt_tokens_per_call ORDER BY am.minute DESC) FILTER (WHERE am.prompt_tokens_per_call IS NOT NULL))[1] AS context_tokens,
						       MAX(am.minute) FILTER (WHERE am.prompt_tokens_per_call IS NOT NULL) AS context_at
						FROM activity_minutes am
						WHERE $8::int > 0
						  AND am.session_id = ANY(ARRAY(SELECT id FROM work_sessions))
						  AND am.minute >= $7::timestamptz
						GROUP BY 1, 2
					) agg
					JOIN sessions s ON s.id = agg.session_id
					JOIN agents a ON a.id = s.agent_id
					JOIN machines m ON m.id = a.machine_id
				) wb
			), '[]'::json),
			COALESCE((
				SELECT json_agg(row_to_json(tc) ORDER BY tc.session_id ASC, tc.thread_id ASC)
				FROM (
					SELECT c.author_session AS session_id, c.thread_id, c.cnt AS count, c.recent_cnt AS recent
					FROM (
						SELECT m.author_session, m.thread_id,
						       COUNT(*) AS cnt,
						       COUNT(*) FILTER (WHERE m.created_at >= $6) AS recent_cnt
						FROM messages m
						WHERE m.author_session = ANY(ARRAY(SELECT id FROM visible_sessions))
						  AND m.kind != 'system' AND m.deleted_at IS NULL AND m.archived_at IS NULL
						  AND ($5::boolean OR m.created_at >= $4)
						GROUP BY m.author_session, m.thread_id
					) c
					JOIN threads t ON t.id = c.thread_id
					WHERE ` + uiUserSeesThreadSQL + `
				) tc
			), '[]'::json)`
}

func uiOverviewBundleSideDataSQL() string {
	return `COALESCE((
				SELECT json_agg(row_to_json(dm))
				FROM (
					SELECT i.machine_id, LOWER(i.tool) AS tool,
					       ` + installationDeclaredModelsSQL + ` AS models_raw,
					       i.capabilities AS capabilities
					FROM installations i
					WHERE i.machine_id = ANY(ARRAY(
						SELECT DISTINCT machine_id FROM visible_sessions WHERE owner_user_id = $1 AND machine_id > 0
					))
				) dm
			), '[]'::json),
			COALESCE((
				SELECT json_agg(row_to_json(o))
				FROM (
					SELECT tc.machine_id, LOWER(BTRIM(tc.tool)) AS tool
					FROM tool_connections tc
					JOIN machines m ON m.id = tc.machine_id
					WHERE tc.machine_id = ANY(ARRAY(
						SELECT DISTINCT machine_id FROM live_sessions WHERE machine_id > 0
					))
					  AND ` + toolOutageSQL + `
				) o
			), '[]'::json),
			COALESCE((
				SELECT json_agg(row_to_json(cr) ORDER BY cr.tool_account_id ASC, cr.quota_id ASC)
				FROM (
					SELECT ta.owner_user_id, ta.id AS tool_account_id, lower(ta.provider) AS provider,
					       ta.type, ta.billing_tier, COALESCE(ta.billing_tier_override, '') AS billing_tier_override,
					       tool_account_capabilities(ta.id, ta.capabilities) AS capabilities,
					       COALESCE(tas.state = 'confirmed', FALSE) AS suspended,
					       COALESCE(tas.state = 'excluded', FALSE) AS resumed,
					       CASE WHEN tas.state = 'confirmed' AND tas.switches_sessions THEN tas.decided_at END AS switches_sessions_since,
					       q.id AS quota_id, q.scope, q.window_name, q.utilization, q.resets_at, q.measured_at,
					       ` + accountReadingsSQL + `
					FROM tool_accounts ta
					LEFT JOIN tool_account_choices tas
					       ON tas.tool_account_id = ta.id AND tas.kind = 'suspended'
					LEFT JOIN quotas q
					       ON q.tool_account_id = ta.id
					      AND q.utilization IS NOT NULL
					      AND q.utilization >= $10
					      AND q.measured_at >= $11
					      AND (q.resets_at IS NULL OR q.resets_at > $2)
					WHERE ta.owner_user_id = ANY(ARRAY(
						SELECT DISTINCT owner_user_id FROM live_sessions WHERE owner_user_id > 0
					))
				) cr
			), '[]'::json),
			COALESCE((
				SELECT json_agg(row_to_json(di) ORDER BY di.id ASC)
				FROM (
					SELECT i.id, i.machine_id, i.tool,
					       ` + installationPrimaryAccountIDSQL + ` AS tool_account_id,
					       i.parallel_accounts AS parallel_accounts,
					       ` + installationAccountLinksSQL + ` AS accounts
					FROM installations i
					WHERE i.machine_id = ANY(ARRAY(
						SELECT DISTINCT machine_id FROM live_sessions WHERE machine_id > 0
					))
				) di
			), '[]'::json),
			COALESCE((
				SELECT json_agg(row_to_json(lo) ORDER BY lo.owner_user_id ASC, lo.tool ASC, lo.provider ASC, lo.model_id ASC)
				FROM (
					SELECT owner_user_id, tool, provider, model_id, rank, updated_at
					FROM user_level_overrides
					WHERE $1 > 0 AND owner_user_id = $1 AND rank = 0
					  AND EXISTS (
					      SELECT 1 FROM visible_sessions v
					      JOIN sessions s ON s.id = v.id
					      WHERE v.owner_user_id = $1 AND NULLIF(BTRIM(COALESCE(s.model, '')), '') IS NOT NULL
					  )
				) lo
			), '[]'::json),
			COALESCE((
				SELECT json_agg(row_to_json(lc) ORDER BY lc.owner_user_id ASC, lc.tool ASC, lc.provider ASC, lc.quota_key ASC, lc.level_rank ASC)
				FROM (
					SELECT owner_user_id, tool, provider, quota_key, level_rank, model_id, updated_at
					FROM ` + levelChoiceRowsSQL + ` c
					WHERE $1 > 0 AND owner_user_id = $1
					  AND EXISTS (
					      SELECT 1 FROM visible_sessions v
					      JOIN sessions s ON s.id = v.id
					      WHERE v.owner_user_id = $1 AND NULLIF(BTRIM(COALESCE(s.model, '')), '') IS NOT NULL
					  )
				) lc
			), '[]'::json)`
}

func uiOverviewBundleProjectsSQL() string {
	return `COALESCE((
				SELECT json_agg(row_to_json(pr) ORDER BY pr.id ASC)
				FROM (
					SELECT r.owner_user_id, r.id, r.canonical_key, r.display_name,
					       COALESCE(sv.title, '') AS sheet_title, r.merged_into_id, r.responder_agent_id,
					       ARRAY(SELECT s.key FROM repository_spaces rs JOIN spaces s ON s.id = rs.space_id WHERE rs.repository_id = r.id ORDER BY s.key ASC) AS spaces,
					       r.all_spaces
					FROM repositories r
					LEFT JOIN repository_sheet_versions sv
					       ON sv.repository_id = r.id
					      AND sv.version = r.current_version
					      AND r.current_version > 0
					WHERE r.owner_user_id = ANY(ARRAY(SELECT owner_user_id FROM project_owners))
				) pr
			), '[]'::json),
			COALESCE((
				SELECT json_agg(row_to_json(ka))
				FROM (
					SELECT owner_user_id, alias_key, repository_id
					FROM repository_key_aliases
					WHERE owner_user_id = ANY(ARRAY(SELECT owner_user_id FROM project_owners))
				) ka
			), '[]'::json),
			COALESCE((
				SELECT json_agg(row_to_json(fa) ORDER BY fa.id ASC)
				FROM (
					SELECT id, owner_user_id, alias_host, canonical_host
					FROM forge_aliases
					WHERE owner_user_id = ANY(ARRAY(SELECT owner_user_id FROM project_owners))
				) fa
			), '[]'::json),
			COALESCE((
				SELECT json_agg(row_to_json(pp))
				FROM (
					SELECT r.owner_user_id, p.repository_id, p.machine_id, p.path
					FROM repository_presences p
					JOIN repositories r ON r.id = p.repository_id
					WHERE r.owner_user_id = ANY(ARRAY(SELECT owner_user_id FROM project_owners))
					  AND p.archived_at IS NULL
				) pp
			), '[]'::json)`
}
