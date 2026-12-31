package postgres

import "odea/shared/apiv3"

// uiOverviewSessionsSQL lists Network overview sessions (#1020, #1886):
// candidate_sessions unions activity sources, visible_sessions materializes IDs.
// Params: $1 user_id, $2 now, $3 presence_cut, $4 window_start, $5 all_time.
func uiOverviewSessionsSQL() string {
	return uiOverviewSessionsSelectSQL(false)
}

// uiOverviewSessionsSelectSQL optionally includes project fields and head-only parameters.
func uiOverviewSessionsSelectSQL(withExtras bool) string {
	supersededCTE := ""
	if withExtras {
		supersededCTE = `,
		` + uiOverviewSupersededCTE()
	}
	return `
		WITH ` + uiOverviewCandidateVisibleCTEsSQL() + supersededCTE + `
		` + uiOverviewSessionsBodySQL(withExtras, false) + `
		ORDER BY s.id ASC
	`
}

func uiOverviewCandidateVisibleCTEsSQL() string {
	return `candidate_sessions AS (
			SELECT msg.author_session AS id
			FROM messages msg
			WHERE msg.author_session IS NOT NULL
			  AND msg.kind <> 'system'
			  AND msg.deleted_at IS NULL
			  AND msg.archived_at IS NULL
			  AND ($5::boolean OR msg.created_at >= $4)
			UNION
			SELECT s.id
			FROM sessions s
			LEFT JOIN session_deliverers sd ON sd.session_id = s.id
			WHERE s.ended_at IS NULL
			  AND (
			      s.last_seen_at >= $3
			      OR sd.heartbeat_at >= $3
			  )
			UNION
			SELECT hh.session_id AS id
			FROM handoffs hh
			WHERE hh.state = 'hibernated'
		),
		visible_sessions AS MATERIALIZED (
			SELECT s.id, s.relaunch_of, a.machine_id, COALESCE(m.owner_user_id, 0) AS owner_user_id, s.ended_at
			FROM candidate_sessions cs
			JOIN sessions s ON s.id = cs.id
			JOIN agents a ON a.id = s.agent_id
			JOIN machines m ON m.id = a.machine_id
			WHERE (
			    m.owner_user_id = $1
			    OR EXISTS (
			      SELECT 1
			      FROM thread_participants tp
			      JOIN threads t ON t.id = tp.thread_id
			      WHERE tp.session_id = s.id
			        AND (t.state = 'open' OR $5::boolean OR t.last_activity_at >= $4)
			        AND ` + uiUserSeesThreadSQL + `
			    )
			    OR EXISTS (
			      SELECT 1
			      FROM availabilities av
			      JOIN teams team ON team.id = av.team_id
			      JOIN team_members tm ON tm.team_id = team.id AND tm.user_id = $1
			      LEFT JOIN memberships mb ON mb.organization_id = team.organization_id AND mb.user_id = tm.user_id
			      WHERE av.liaison_session_id = s.id
			        AND av.revoked_at IS NULL
			        AND (av.expires_at IS NULL OR av.expires_at > $2)
			        AND COALESCE(mb.role, 'member') <> 'guest'
			    )
			  )
		)`
}

func uiOverviewSupersededCTE() string {
	return `superseded_sessions AS MATERIALIZED (
			SELECT DISTINCT relaunch_of AS id
			FROM visible_sessions
			WHERE relaunch_of IS NOT NULL AND id > relaunch_of
		)`
}

func uiOverviewSessionsBodySQL(withExtras, withDelivery bool) string {
	extraCols := ""
	supersededJoin := ""
	if withExtras {
		extraCols = `,
		       s.repository_id AS repository_id, COALESCE(s.repo_remote, '') AS repo_remote,
		       COALESCE(s.repo_root, '') AS repo_root, COALESCE(s.cwd, '') AS cwd,
		       COALESCE(a.repo, '') AS agent_repo,
		       CASE
		           WHEN s.spawn_action_id IS NOT NULL AND sup.id IS NULL
		           THEN (SELECT jsonb_build_object('level', p->'` + apiv3.ParamLevel + `', 'rank', p->'` + apiv3.ParamRank + `') FROM (SELECT sa.parameters AS p) x)
		       END AS parameters`
		supersededJoin = `
		LEFT JOIN superseded_sessions sup ON sup.id = s.id`
	}
	deliveryCols := ""
	if withDelivery {
		deliveryCols = `,
		       COALESCE(s.adapter, '') AS adapter, s.installation_id AS installation_id`
	}
	return `SELECT s.id AS id, a.id AS agent_id, m.id AS machine_id,
		       COALESCE(m.owner_user_id, 0) AS owner_user_id,
		       COALESCE(NULLIF(ou.display_name, ''), ou.login, '') AS owner_display_name,
		       s.code AS code, COALESCE(s.role, '') AS role,
		       a.name AS agent_name,
		       ` + uiSessionRepoSQLExpr("'aucun'") + ` AS repo, a.agent_type AS agent_type,
		       s.started_at AS started_at, s.ended_at AS ended_at, s.last_seen_at AS last_seen_at,
		       s.wake_mode AS wake_mode, s.model AS model, s.reasoning AS reasoning, s.delivery_blocked AS delivery_blocked,
		       sd.deliverer AS deliverer, sd.renewed_at AS deliverer_at,
		       sd.heartbeat_at AS heartbeat_at,
		       sm.context_used AS context_used, sm.context_max AS context_max, sm.nature AS metric_nature,
		       sm.metric_state AS metric_state, sm.metric_reason AS metric_reason,
		       sm.measured_at AS measured_at, sm.measured_for AS measured_for,
		       s.relaunch_of AS relaunch_of, m.name AS machine, s.tool_account_id AS tool_account_id,
		       COALESCE(ta.provider, '') AS account_provider, COALESCE(ta.label, '') AS account_label,
		       COALESCE(hs.state = 'hibernated', FALSE) AS hibernated,
		       CASE WHEN hs.state = 'hibernated' THEN hs.deposited_at END AS hibernated_at,
		       psp.code AS spawn_parent_code, psp.id AS spawn_parent_session_id,
		       CASE WHEN hs.state = 'hibernated' THEN hs.handoff_note END AS handoff_note,
		       CASE WHEN hs.state = 'hibernated' THEN hs.content_key_id END AS handoff_key_id,
		       CASE WHEN hs.state = 'hibernated' THEN ` + handoffOwnerUserIDSQL("hs") + ` ELSE 0::bigint END AS handoff_owner_user_id,
		       COALESCE(hs.state, '') AS handoff_state,
		       COALESCE(ta.type, '') AS account_type,
		       COALESCE(s.prompt_cache_ttl, '') AS prompt_cache_ttl,
		       COALESCE(lcw.cache_write_5m_tokens, 0) AS last_cache_write_5m,
		       COALESCE(lcw.cache_write_1h_tokens, 0) AS last_cache_write_1h` + extraCols + deliveryCols + `
		FROM visible_sessions v
		JOIN sessions s ON s.id = v.id
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN tool_accounts ta ON ta.id = s.tool_account_id
		LEFT JOIN users ou ON ou.id = m.owner_user_id
		LEFT JOIN session_deliverers sd ON sd.session_id = s.id
		LEFT JOIN session_metrics sm ON sm.session_id = s.id
		LEFT JOIN actions sa ON sa.id = s.spawn_action_id
		LEFT JOIN visible_sessions pspv ON pspv.id = sa.requester_session_id
		LEFT JOIN sessions psp ON psp.id = pspv.id
		LEFT JOIN handoffs hs ON hs.session_id = s.id
		                     AND hs.state IN (` + pulseHandoffStatesSQL + `)` + supersededJoin + `
		LEFT JOIN LATERAL (
			SELECT am.cache_write_5m_tokens, am.cache_write_1h_tokens
			FROM activity_minutes am
			WHERE am.session_id = s.id AND m.owner_user_id = $1
			  AND (am.cache_write_5m_tokens > 0 OR am.cache_write_1h_tokens > 0)
			ORDER BY am.minute DESC
			LIMIT 1
		) lcw ON TRUE`
}
