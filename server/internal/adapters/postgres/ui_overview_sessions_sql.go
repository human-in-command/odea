package postgres

import "odea/shared/apiv3"

// uiOverviewSessionsSQL lists the sessions the Network overview shows: open sessions alive
// or active in the window, ended sessions that spoke in the window, restricted to what the
// user may see. What exists is listed: a sleeping session keeps its place whatever
// the window is (#1020). Parameters: $1 user id, $2 now, $3 presence cut,
// $4 window start, $5 all time.
//
// Shape (#1886): candidate_sessions unions the three activity sources, visible_sessions
// materializes the filtered IDs, and one LEFT JOIN replaces the two lateral handoffs reads.
func uiOverviewSessionsSQL() string {
	return uiOverviewSessionsSelectSQL(false)
}

// uiOverviewSessionsSelectSQL returns the sessions query, optionally including project
// fields and head-only launch parameters for reqcache.SessionExtras.
func uiOverviewSessionsSelectSQL(withExtras bool) string {
	supersededCTE := ""
	extraCols := ""
	supersededJoin := ""
	if withExtras {
		supersededCTE = `,
		superseded_sessions AS MATERIALIZED (
			SELECT DISTINCT relaunch_of AS id
			FROM visible_sessions
			WHERE relaunch_of IS NOT NULL AND id > relaunch_of
		)`
		extraCols = `,
		       s.repository_id, COALESCE(s.repo_remote, ''), COALESCE(s.repo_root, ''), COALESCE(s.cwd, ''),
		       COALESCE(a.repo, ''),
		       CASE
		           WHEN s.spawn_action_id IS NOT NULL AND sup.id IS NULL
		           THEN (SELECT jsonb_build_object('level', p->'` + apiv3.ParamLevel + `', 'rank', p->'` + apiv3.ParamRank + `') FROM (SELECT sa.parameters AS p) x)
		       END`
		supersededJoin = `
		LEFT JOIN superseded_sessions sup ON sup.id = s.id`
	}
	return `
		WITH candidate_sessions AS (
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
			      OR COALESCE(sd.heartbeat_at, s.deliverer_at) >= $3
			  )
			UNION
			SELECT hh.session_id AS id
			FROM handoffs hh
			WHERE hh.state = 'hibernated'
		),
		visible_sessions AS MATERIALIZED (
			SELECT s.id, s.relaunch_of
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
		)` + supersededCTE + `
		SELECT s.id, a.id, m.id, COALESCE(m.owner_user_id, 0), COALESCE(NULLIF(ou.display_name, ''), ou.login, ''),
		       s.code, COALESCE(s.role, ''),
		       CASE WHEN a.agent_type = 'human' THEN a.name || '@odea' ELSE a.name || '@' || m.name END,
		       a.name,
		       ` + uiSessionRepoSQLExpr("'aucun'") + `, a.agent_type, s.started_at, s.ended_at, s.last_seen_at,
		       s.wake_mode, s.model, s.reasoning, s.delivery_blocked,
		       COALESCE(sd.deliverer, s.deliverer), s.deliverer_at, COALESCE(sd.heartbeat_at, s.deliverer_at),
		       sm.context_used, sm.context_max, sm.nature, sm.metric_state, sm.metric_reason, sm.measured_at, sm.measured_for,
		       s.relaunch_of, m.name, s.tool_account_id, COALESCE(ta.provider, ''), COALESCE(ta.label, ''),
		       COALESCE(hs.state = 'hibernated', FALSE),
		       CASE WHEN hs.state = 'hibernated' THEN hs.deposited_at END,
		       psp.code,
		       CASE WHEN hs.state = 'hibernated' THEN length(hs.handoff_note) END,
		       COALESCE(hs.state, '')` + extraCols + `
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
		ORDER BY s.id ASC
	`
}
