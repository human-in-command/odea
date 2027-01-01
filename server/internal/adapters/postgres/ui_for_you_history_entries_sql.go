package postgres

import "strings"

func ForYouHistoryEntriesQueryForExplain() string {
	return forYouHistoryEntriesQuery()
}

func forYouHistoryEntriesQuery() string {
	return strings.Join([]string{
		"SELECT * FROM (" + forYouHistoryDecksBranchSQL + ") AS decks_hist",
		"UNION ALL",
		"SELECT * FROM (" + forYouHistoryPermissionsBranchSQL + ") AS perms_hist",
		"UNION ALL",
		"SELECT * FROM (" + forYouHistoryConsentsBranchSQL + ") AS consents_hist",
		"UNION ALL",
		"SELECT * FROM (" + forYouHistoryJoinRequestsBranchSQL + ") AS joins_hist",
		"UNION ALL",
		"SELECT * FROM (" + forYouHistoryEnrollmentsBranchSQL + ") AS enrolls_hist",
		"UNION ALL",
		"SELECT * FROM (" + forYouHistoryAgentInvitesBranchSQL + ") AS invites_hist",
		"UNION ALL",
		"SELECT * FROM (" + forYouHistoryGatewaysBranchSQL + ") AS gateways_hist",
		"UNION ALL",
		"SELECT * FROM (" + forYouHistoryAlertsBranchSQL + ") AS alerts_hist",
		"UNION ALL",
		"SELECT * FROM (" + forYouHistorySubscriptionRequestsBranchSQL + ") AS requests_hist",
		"UNION ALL",
		"SELECT * FROM (" + forYouHistorySecretApprovalsBranchSQL + ") AS secrets_hist",
		"UNION ALL",
		"SELECT * FROM (" + forYouHistorySessionEndsBranchSQL + ") AS ends_hist",
		"UNION ALL",
		"SELECT * FROM (" + forYouHistoryStructureRequestsBranchSQL + ") AS structures_hist",
		"ORDER BY decided_at DESC, kind ASC, id DESC",
	}, "\n")
}

var forYouHistoryDecksBranchSQL = `
	SELECT 'deck'::text AS kind,
	       d.id,
	       d.nature AS sub_state,
	       d.state AS raw_outcome,
	       d.title,
	       COALESCE(d.question, '') AS summary,
	       ''::text AS detail,
	       CASE WHEN oa.id IS NULL THEN '' WHEN gw.id IS NOT NULL THEN gw.name ELSE oa.name END AS actor_handle,
	       om.name AS actor_machine,
	       COALESCE(om.owner_user_id <> $1, FALSE) AS actor_hidden,
	       COALESCE(oa.id, 0)::bigint AS actor_id,
	       COALESCE(oa.agent_type, '') AS actor_type,
	       COALESCE(oa.user_id, om.owner_user_id, 0)::bigint AS actor_owner_id,
	       COALESCE(NULLIF(ou.display_name, ''), ou.login, '') AS actor_owner_name,
	       (gw.id IS NOT NULL) AS actor_is_guest,
	       CASE WHEN om.owner_user_id = $1 OR om.owner_user_id IS NULL THEN cs.code ELSE NULL END AS actor_session_code,
	       cs.role AS actor_session_role,
	       CASE WHEN om.owner_user_id = $1 OR om.owner_user_id IS NULL THEN NULLIF(oa.repo, '') ELSE NULL END AS actor_repo,
	       COALESCE(NULLIF(u1.display_name, ''), u1.login, '') AS decided_by,
	       FALSE AS decided_by_me,
	       NULL::bigint AS machine_id,
	       ''::text AS machine_name,
	       ''::text AS tool,
	       t.thread_id::bigint AS thread_id,
	       t.subject AS thread_subject,
	       t.content_key_id AS thread_content_key_id,
	       t.team_id AS thread_team_id,
	       NULL::bigint AS session_id,
	       NULL::bigint AS repository_id,
	       ''::text AS repository_key,
	       '{}'::text[] AS spaces,
	       FALSE AS all_spaces,
	       COALESCE(d.answered_round, d.round)::int AS int1,
	       NULL::int AS int2,
	       0::int AS int3,
	       0::int AS int4,
	       ''::text AS user_code,
	       ''::text AS requested_ip,
	       rc.slot AS color_slot,
	       rc.color AS color_hex,
	       COALESCE(d.ready_at, d.created_at) AS created_at,
	       CASE
	           WHEN d.state = 'reviewed' OR (d.state = 'draft' AND d.round > 1 AND d.answered_round = d.round - 1)
	           THEN COALESCE(d.reviewed_at, dr.filed_at, t.closed_at, d.ready_at, d.created_at)
	           ELSE COALESCE(dr.filed_at, t.closed_at, d.ready_at, d.created_at)
	       END AS decided_at,
	       jsonb_build_object(
	           'round', d.round,
	           'answered_round', d.answered_round,
	           'read_answered_round', dr.answered_round,
	           'thread_state', t.state,
	           'filed', dr.filed_at IS NOT NULL,
	           'deck_thread_id', d.thread_id,
	           'content_key_id', d.content_key_id,
	           'has_question', d.question IS NOT NULL
	       ) AS result_json,
	       NULL::text AS result_key_id
	FROM decks d
	JOIN LATERAL (
	    SELECT dt.thread_id, t2.subject, t2.content_key_id, t2.team_id, t2.state, t2.closed_at
	    FROM deck_threads dt
	    JOIN threads t2 ON t2.id = dt.thread_id
	    WHERE dt.deck_id = d.id
	      AND t2.state <> 'archived'
	      AND ` + uiUserSeesThreadAliasSQL("t2") + `
	    ORDER BY (t2.state = 'open') DESC, dt.is_origin DESC, dt.attached_at ASC, dt.thread_id ASC
	    LIMIT 1
	) t ON TRUE
	LEFT JOIN deck_reads dr ON dr.deck_id = d.id AND dr.user_id = $1
	LEFT JOIN users u1 ON u1.id = $1
	LEFT JOIN agents oa ON oa.id = d.owner_agent
	LEFT JOIN machines om ON om.id = oa.machine_id
	LEFT JOIN users ou ON ou.id = COALESCE(oa.user_id, om.owner_user_id)
	LEFT JOIN sessions cs ON cs.id = d.created_session
	LEFT JOIN gateways gw ON gw.agent_id = d.owner_agent AND gw.thread_id = t.thread_id
	LEFT JOIN repo_colors rc ON rc.owner_user_id = $1 AND rc.repo = oa.repo
	  AND (om.owner_user_id = $1 OR om.owner_user_id IS NULL)
	  AND oa.repo NOT IN ('', 'aucun')
	WHERE d.archived_at IS NULL
	  AND d.audience <> 'agents'
	  AND (
	      d.state = 'reviewed'
	      OR (d.state = 'draft' AND d.round > 1 AND d.answered_round = d.round - 1)
	      OR (dr.filed_at IS NOT NULL AND (d.ready_at IS NULL OR d.ready_at <= dr.filed_at))
	      OR (t.state = 'closed' AND d.state <> 'draft')
	  )
	ORDER BY decided_at DESC, d.id DESC
	LIMIT $2
`

const forYouHistoryPermissionsBranchSQL = `
	SELECT 'permission'::text AS kind,
	       pr.id,
	       pr.kind AS sub_state,
	       pr.state AS raw_outcome,
	       COALESCE(NULLIF(pr.tool, ''), pr.kind) AS title,
	       pr.reason AS summary,
	       COALESCE(pr.decision, '') AS detail,
	       a.name AS actor_handle,
	       m.name AS actor_machine,
	       FALSE AS actor_hidden,
	       a.id AS actor_id,
	       COALESCE(a.agent_type, '') AS actor_type,
	       m.owner_user_id AS actor_owner_id,
	       ''::text AS actor_owner_name,
	       FALSE AS actor_is_guest,
	       s.code AS actor_session_code,
	       s.role AS actor_session_role,
	       NULLIF(a.repo, '') AS actor_repo,
	       COALESCE(pr.decided_by, '') AS decided_by,
	       (pr.state IN ('allowed', 'denied')) AS decided_by_me,
	       pr.machine_id::bigint AS machine_id,
	       m.name AS machine_name,
	       COALESCE(pr.tool, '') AS tool,
	       NULL::bigint AS thread_id,
	       ''::text AS thread_subject,
	       NULL::text AS thread_content_key_id,
	       NULL::bigint AS thread_team_id,
	       pr.session_id::bigint AS session_id,
	       NULL::bigint AS repository_id,
	       ''::text AS repository_key,
	       '{}'::text[] AS spaces,
	       FALSE AS all_spaces,
	       NULL::int AS int1,
	       NULL::int AS int2,
	       0::int AS int3,
	       0::int AS int4,
	       ''::text AS user_code,
	       ''::text AS requested_ip,
	       rc.slot AS color_slot,
	       rc.color AS color_hex,
	       COALESCE(pr.since, pr.created_at) AS created_at,
	       COALESCE(pr.decided_at, pr.updated_at, pr.created_at) AS decided_at,
	       NULL::jsonb AS result_json,
	       pr.content_key_id AS result_key_id
	FROM permission_requests pr
	JOIN sessions s ON s.id = pr.session_id
	JOIN agents a ON a.id = s.agent_id
	JOIN machines m ON m.id = pr.machine_id
	LEFT JOIN repo_colors rc ON rc.owner_user_id = $1 AND rc.repo = a.repo AND a.repo NOT IN ('', 'aucun')
	WHERE m.owner_user_id = $1
	  AND (pr.state <> 'open' OR pr.decided_at IS NOT NULL)
	ORDER BY decided_at DESC, pr.id DESC
	LIMIT $2
`

const forYouHistoryConsentsBranchSQL = `
	SELECT 'launch_consent'::text AS kind,
	       act.id,
	       act.state AS sub_state,
	       act.state AS raw_outcome,
	       COALESCE(NULLIF(i.tool, ''), NULLIF(act.parameters->>'tool', ''), 'tool') AS title,
	       ''::text AS summary,
	       ''::text AS detail,
	       ''::text AS actor_handle,
	       NULL::text AS actor_machine,
	       FALSE AS actor_hidden,
	       0::bigint AS actor_id,
	       ''::text AS actor_type,
	       m.owner_user_id AS actor_owner_id,
	       ''::text AS actor_owner_name,
	       FALSE AS actor_is_guest,
	       NULL::text AS actor_session_code,
	       NULL::text AS actor_session_role,
	       NULL::text AS actor_repo,
	       CASE WHEN act.requester_kind = 'operator' AND act.state IN ('done', 'rejected') THEN act.requester_handle ELSE '' END AS decided_by,
	       COALESCE((act.requester_kind = 'operator' AND act.state IN ('done', 'rejected')), FALSE) AS decided_by_me,
	       m.id::bigint AS machine_id,
	       m.name AS machine_name,
	       COALESCE(NULLIF(i.tool, ''), NULLIF(act.parameters->>'tool', ''), '') AS tool,
	       NULL::bigint AS thread_id,
	       ''::text AS thread_subject,
	       NULL::text AS thread_content_key_id,
	       NULL::bigint AS thread_team_id,
	       NULL::bigint AS session_id,
	       NULL::bigint AS repository_id,
	       ''::text AS repository_key,
	       '{}'::text[] AS spaces,
	       FALSE AS all_spaces,
	       NULL::int AS int1,
	       NULL::int AS int2,
	       0::int AS int3,
	       0::int AS int4,
	       ''::text AS user_code,
	       ''::text AS requested_ip,
	       NULL::int AS color_slot,
	       NULL::text AS color_hex,
	       act.requested_at AS created_at,
	       COALESCE(act.finished_at, act.requested_at) AS decided_at,
	       act.result AS result_json,
	       act.content_key_id AS result_key_id
	FROM actions act
	JOIN installations i ON i.id = act.target_installation_id
	JOIN machines m ON m.id = i.machine_id
	WHERE m.owner_user_id = $1
	  AND act.type = $3
	  AND act.state NOT IN ('requested', 'in_progress')
	ORDER BY decided_at DESC, act.id DESC
	LIMIT $2
`

const forYouHistoryJoinRequestsBranchSQL = `
	SELECT 'join_request'::text AS kind,
	       er.id,
	       er.state AS sub_state,
	       er.state AS raw_outcome,
	       t.subject AS title,
	       er.reason AS summary,
	       er.decision_note AS detail,
	       CASE WHEN gw.id IS NOT NULL THEN gw.name ELSE a.name END AS actor_handle,
	       m.name AS actor_machine,
	       COALESCE(m.owner_user_id <> $1, TRUE) AS actor_hidden,
	       a.id AS actor_id,
	       COALESCE(a.agent_type, '') AS actor_type,
	       COALESCE(a.user_id, m.owner_user_id, 0)::bigint AS actor_owner_id,
	       COALESCE(NULLIF(ou.display_name, ''), ou.login, '') AS actor_owner_name,
	       (gw.id IS NOT NULL) AS actor_is_guest,
	       CASE WHEN m.owner_user_id = $1 THEN s.code ELSE NULL END AS actor_session_code,
	       s.role AS actor_session_role,
	       CASE WHEN m.owner_user_id = $1 THEN NULLIF(a.repo, '') ELSE NULL END AS actor_repo,
	       COALESCE(NULLIF(du.display_name, ''), du.login, '') AS decided_by,
	       COALESCE(er.decided_by = $1, FALSE) AS decided_by_me,
	       CASE WHEN m.owner_user_id = $1 THEN m.id ELSE NULL END::bigint AS machine_id,
	       CASE WHEN m.owner_user_id = $1 THEN m.name ELSE '' END AS machine_name,
	       ''::text AS tool,
	       er.thread_id::bigint AS thread_id,
	       t.subject AS thread_subject,
	       t.content_key_id AS thread_content_key_id,
	       t.team_id AS thread_team_id,
	       er.session_id::bigint AS session_id,
	       NULL::bigint AS repository_id,
	       ''::text AS repository_key,
	       '{}'::text[] AS spaces,
	       FALSE AS all_spaces,
	       NULL::int AS int1,
	       NULL::int AS int2,
	       0::int AS int3,
	       0::int AS int4,
	       ''::text AS user_code,
	       ''::text AS requested_ip,
	       rc.slot AS color_slot,
	       rc.color AS color_hex,
	       er.created_at AS created_at,
	       er.resolved_at AS decided_at,
	       NULL::jsonb AS result_json,
	       er.content_key_id AS result_key_id
	FROM entry_requests er
	JOIN threads t ON t.id = er.thread_id
	JOIN agents a ON a.id = er.agent_id
	JOIN machines m ON m.id = a.machine_id
	LEFT JOIN users ou ON ou.id = COALESCE(a.user_id, m.owner_user_id)
	LEFT JOIN sessions s ON s.id = er.session_id
	LEFT JOIN users du ON du.id = er.decided_by
	LEFT JOIN gateways gw ON gw.agent_id = er.agent_id AND gw.thread_id = er.thread_id
	LEFT JOIN repo_colors rc ON rc.owner_user_id = $1 AND rc.repo = a.repo
	  AND m.owner_user_id = $1 AND a.repo NOT IN ('', 'aucun')
	WHERE er.resolved_at IS NOT NULL
	  AND t.state <> 'archived'
	  AND ` + uiUserSeesThreadSQL + `
	ORDER BY er.resolved_at DESC, er.id DESC
	LIMIT $2
`

const forYouHistoryEnrollmentsBranchSQL = `
	SELECT 'enrollment'::text AS kind,
	       e.id,
	       e.kind AS sub_state,
	       e.state AS raw_outcome,
	       e.machine_name AS title,
	       ''::text AS summary,
	       COALESCE(e.decision_note, '') AS detail,
	       ''::text AS actor_handle,
	       NULL::text AS actor_machine,
	       FALSE AS actor_hidden,
	       0::bigint AS actor_id,
	       ''::text AS actor_type,
	       COALESCE(e.owner_user_id, 0)::bigint AS actor_owner_id,
	       ''::text AS actor_owner_name,
	       FALSE AS actor_is_guest,
	       NULL::text AS actor_session_code,
	       NULL::text AS actor_session_role,
	       NULL::text AS actor_repo,
	       COALESCE(e.decided_by, '') AS decided_by,
	       COALESCE((e.state IN ('approved', 'delivered', 'rejected') AND (
	           (e.owner_user_id = $1 AND COALESCE(e.decided_by, '') = '')
	           OR LOWER(COALESCE(e.decided_by, '')) IN (LOWER(COALESCE(u1.login, '')), LOWER(COALESCE(u1.login, '') || '@' || $4::text), LOWER(COALESCE(u1.display_name, '')))
	       )), FALSE) AS decided_by_me,
	       NULL::bigint AS machine_id,
	       e.machine_name AS machine_name,
	       ''::text AS tool,
	       NULL::bigint AS thread_id,
	       ''::text AS thread_subject,
	       NULL::text AS thread_content_key_id,
	       NULL::bigint AS thread_team_id,
	       NULL::bigint AS session_id,
	       NULL::bigint AS repository_id,
	       ''::text AS repository_key,
	       '{}'::text[] AS spaces,
	       FALSE AS all_spaces,
	       NULL::int AS int1,
	       NULL::int AS int2,
	       0::int AS int3,
	       0::int AS int4,
	       e.user_code AS user_code,
	       COALESCE(e.requested_ip, '') AS requested_ip,
	       NULL::int AS color_slot,
	       NULL::text AS color_hex,
	       e.requested_at AS created_at,
	       COALESCE(e.decided_at, e.delivered_at, e.expires_at, e.requested_at) AS decided_at,
	       NULL::jsonb AS result_json,
	       NULL::text AS result_key_id
	FROM enrollments e
	LEFT JOIN users u1 ON u1.id = $1
	WHERE e.state <> 'pending'
	  AND e.owner_user_id = $1
	ORDER BY decided_at DESC, e.id DESC
	LIMIT $2
`

const forYouHistoryAgentInvitesBranchSQL = `
	SELECT 'agent_invite'::text AS kind,
	       p.id,
	       p.state AS sub_state,
	       p.state AS raw_outcome,
	       a.name || '@' || m.name AS title,
	       p.reason AS summary,
	       tm.name AS detail,
	       p.requester_handle AS actor_handle,
	       NULL::text AS actor_machine,
	       FALSE AS actor_hidden,
	       a.id AS actor_id,
	       COALESCE(a.agent_type, '') AS actor_type,
	       p.owner_user_id AS actor_owner_id,
	       ''::text AS actor_owner_name,
	       FALSE AS actor_is_guest,
	       ts.code AS actor_session_code,
	       ts.role AS actor_session_role,
	       NULLIF(a.repo, '') AS actor_repo,
	       COALESCE(NULLIF(du.display_name, ''), du.login, '') AS decided_by,
	       COALESCE(p.decided_by = $1, FALSE) AS decided_by_me,
	       m.id::bigint AS machine_id,
	       m.name AS machine_name,
	       ''::text AS tool,
	       p.thread_id::bigint AS thread_id,
	       t.subject AS thread_subject,
	       t.content_key_id AS thread_content_key_id,
	       p.team_id::bigint AS thread_team_id,
	       p.target_session_id::bigint AS session_id,
	       NULL::bigint AS repository_id,
	       ''::text AS repository_key,
	       '{}'::text[] AS spaces,
	       FALSE AS all_spaces,
	       NULL::int AS int1,
	       NULL::int AS int2,
	       0::int AS int3,
	       0::int AS int4,
	       ''::text AS user_code,
	       ''::text AS requested_ip,
	       rc.slot AS color_slot,
	       rc.color AS color_hex,
	       p.created_at AS created_at,
	       COALESCE(p.decided_at, p.created_at) AS decided_at,
	       NULL::jsonb AS result_json,
	       p.content_key_id AS result_key_id
	FROM pending_agent_invites p
	JOIN threads t ON t.id = p.thread_id
	JOIN teams tm ON tm.id = p.team_id
	JOIN agents a ON a.id = p.target_agent_id
	JOIN machines m ON m.id = a.machine_id
	LEFT JOIN sessions ts ON ts.id = p.target_session_id
	LEFT JOIN users du ON du.id = p.decided_by
	LEFT JOIN repo_colors rc ON rc.owner_user_id = $1 AND rc.repo = a.repo AND a.repo NOT IN ('', 'aucun')
	WHERE p.owner_user_id = $1
	  AND p.state <> 'pending'
	  AND t.state <> 'archived'
	ORDER BY decided_at DESC, p.id DESC
	LIMIT $2
`

const forYouHistoryGatewaysBranchSQL = `
	SELECT 'gateway_proposal'::text AS kind,
	       g.id,
	       g.action AS sub_state,
	       g.state AS raw_outcome,
	       g.name AS title,
	       g.reason AS summary,
	       g.permissions AS detail,
	       g.requester_handle AS actor_handle,
	       NULL::text AS actor_machine,
	       FALSE AS actor_hidden,
	       0::bigint AS actor_id,
	       ''::text AS actor_type,
	       0::bigint AS actor_owner_id,
	       ''::text AS actor_owner_name,
	       FALSE AS actor_is_guest,
	       NULL::text AS actor_session_code,
	       NULL::text AS actor_session_role,
	       NULL::text AS actor_repo,
	       COALESCE(NULLIF(du.display_name, ''), du.login, '') AS decided_by,
	       COALESCE(g.decided_by = $1, FALSE) AS decided_by_me,
	       NULL::bigint AS machine_id,
	       ''::text AS machine_name,
	       ''::text AS tool,
	       g.thread_id::bigint AS thread_id,
	       t.subject AS thread_subject,
	       t.content_key_id AS thread_content_key_id,
	       t.team_id AS thread_team_id,
	       NULL::bigint AS session_id,
	       NULL::bigint AS repository_id,
	       ''::text AS repository_key,
	       '{}'::text[] AS spaces,
	       FALSE AS all_spaces,
	       g.duration_h::int AS int1,
	       NULL::int AS int2,
	       0::int AS int3,
	       0::int AS int4,
	       ''::text AS user_code,
	       ''::text AS requested_ip,
	       NULL::int AS color_slot,
	       NULL::text AS color_hex,
	       g.created_at AS created_at,
	       COALESCE(g.decided_at, g.created_at) AS decided_at,
	       NULL::jsonb AS result_json,
	       g.content_key_id AS result_key_id
	FROM gateway_proposals g
	JOIN threads t ON t.id = g.thread_id
	LEFT JOIN users du ON du.id = g.decided_by
	WHERE g.state <> 'pending'
	  AND t.state <> 'archived'
	  AND ` + uiUserSeesThreadSQL + `
	ORDER BY decided_at DESC, g.id DESC
	LIMIT $2
`

const forYouHistoryAlertsBranchSQL = `
	SELECT 'project_alert'::text AS kind,
	       a.id,
	       a.kind AS sub_state,
	       COALESCE(a.resolution, 'kept') AS raw_outcome,
	       r.display_name AS title,
	       a.reason AS summary,
	       ''::text AS detail,
	       a.actor_label AS actor_handle,
	       NULL::text AS actor_machine,
	       FALSE AS actor_hidden,
	       0::bigint AS actor_id,
	       ''::text AS actor_type,
	       a.owner_user_id AS actor_owner_id,
	       ''::text AS actor_owner_name,
	       FALSE AS actor_is_guest,
	       NULL::text AS actor_session_code,
	       NULL::text AS actor_session_role,
	       NULLIF(r.display_name, '') AS actor_repo,
	       COALESCE(a.resolved_by, '') AS decided_by,
	       COALESCE(a.resolution IN ('kept', 'restored'), FALSE) AS decided_by_me,
	       NULL::bigint AS machine_id,
	       ''::text AS machine_name,
	       ''::text AS tool,
	       NULL::bigint AS thread_id,
	       ''::text AS thread_subject,
	       NULL::text AS thread_content_key_id,
	       NULL::bigint AS thread_team_id,
	       NULL::bigint AS session_id,
	       a.repository_id::bigint AS repository_id,
	       r.canonical_key AS repository_key,
	       ARRAY(SELECT s.key FROM repository_spaces rs JOIN spaces s ON s.id = rs.space_id WHERE rs.repository_id = r.id ORDER BY s.key ASC) AS spaces,
	       r.all_spaces AS all_spaces,
	       a.base_version::int AS int1,
	       a.new_version::int AS int2,
	       0::int AS int3,
	       0::int AS int4,
	       ''::text AS user_code,
	       ''::text AS requested_ip,
	       rc.slot AS color_slot,
	       rc.color AS color_hex,
	       a.created_at AS created_at,
	       a.resolved_at AS decided_at,
	       NULL::jsonb AS result_json,
	       NULL::text AS result_key_id
	FROM repository_alerts a
	JOIN repositories r ON r.id = a.repository_id
	LEFT JOIN repo_colors rc ON rc.owner_user_id = $1 AND rc.repo = r.display_name
	WHERE a.owner_user_id = $1
	  AND a.resolved_at IS NOT NULL
	ORDER BY a.resolved_at DESC, a.id DESC
	LIMIT $2
`

var forYouHistorySubscriptionRequestsBranchSQL = `
	SELECT 'subscription_request'::text AS kind,
	       e.id,
	       e.state AS sub_state,
	       e.state AS raw_outcome,
	       ta.label AS title,
	       COALESCE(e.failure, '') AS summary,
	       ta.provider AS detail,
	       COALESCE(ra.name, '') AS actor_handle,
	       rm.name AS actor_machine,
	       COALESCE(rm.owner_user_id <> $1, FALSE) AS actor_hidden,
	       COALESCE(ra.id, 0)::bigint AS actor_id,
	       COALESCE(ra.agent_type, '') AS actor_type,
	       COALESCE(ra.user_id, rm.owner_user_id, e.owner_user_id)::bigint AS actor_owner_id,
	       ''::text AS actor_owner_name,
	       FALSE AS actor_is_guest,
	       rs.code AS actor_session_code,
	       rs.role AS actor_session_role,
	       NULLIF(ra.repo, '') AS actor_repo,
	       COALESCE(NULLIF(u.display_name, ''), u.login, '') AS decided_by,
	       COALESCE(e.answered_by = $1, FALSE) AS decided_by_me,
	       e.machine_id::bigint AS machine_id,
	       COALESCE(m.name, '') AS machine_name,
	       ''::text AS tool,
	       t.id::bigint AS thread_id,
	       COALESCE(t.subject, '') AS thread_subject,
	       t.content_key_id AS thread_content_key_id,
	       t.team_id AS thread_team_id,
	       NULL::bigint AS session_id,
	       NULL::bigint AS repository_id,
	       ''::text AS repository_key,
	       '{}'::text[] AS spaces,
	       FALSE AS all_spaces,
	       NULL::int AS int1,
	       NULL::int AS int2,
	       0::int AS int3,
	       0::int AS int4,
	       ''::text AS user_code,
	       ''::text AS requested_ip,
	       NULL::int AS color_slot,
	       NULL::text AS color_hex,
	       e.created_at AS created_at,
	       COALESCE(e.closed_at, e.created_at) AS decided_at,
	       jsonb_build_object('setting', e.change, 'value_before', e.value_before, 'value', e.value_asked) AS result_json,
	       NULL::text AS result_key_id
	FROM credential_entrustments e
	JOIN tool_accounts ta ON ta.id = e.tool_account_id
	LEFT JOIN machines m ON m.id = e.machine_id
	LEFT JOIN sessions rs ON rs.id = e.requester_session_id
	LEFT JOIN agents ra ON ra.id = rs.agent_id
	LEFT JOIN machines rm ON rm.id = ra.machine_id
	LEFT JOIN users u ON u.id = e.answered_by
	LEFT JOIN threads t ON t.id = e.thread_id AND ` + uiUserSeesThreadSQL + `
	WHERE e.owner_user_id = $1
	  AND e.state <> 'pending'
	ORDER BY decided_at DESC, e.id DESC
	LIMIT $2
`
