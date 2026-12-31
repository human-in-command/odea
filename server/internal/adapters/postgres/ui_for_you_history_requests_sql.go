package postgres

var forYouHistorySecretApprovalsBranchSQL = `
	SELECT 'secret_approval'::text AS kind,
	       ap.secret_id AS id,
	       ap.state AS sub_state,
	       ap.state AS raw_outcome,
	       ''::text AS title,
	       ''::text AS summary,
	       ''::text AS detail,
	       COALESCE(ra.name, '') AS actor_handle,
	       rm.name AS actor_machine,
	       COALESCE(rm.owner_user_id <> $1, FALSE) AS actor_hidden,
	       COALESCE(ra.id, 0)::bigint AS actor_id,
	       COALESCE(ra.agent_type, '') AS actor_type,
	       COALESCE(ra.user_id, rm.owner_user_id, ap.owner_user_id)::bigint AS actor_owner_id,
	       ''::text AS actor_owner_name,
	       FALSE AS actor_is_guest,
	       rs.code AS actor_session_code,
	       rs.role AS actor_session_role,
	       NULLIF(ra.repo, '') AS actor_repo,
	       COALESCE(NULLIF(u.display_name, ''), u.login, '') AS decided_by,
	       COALESCE(ap.answered_by = $1, FALSE) AS decided_by_me,
	       NULL::bigint AS machine_id,
	       ''::text AS machine_name,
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
	       ap.created_at AS created_at,
	       COALESCE(ap.closed_at, ap.created_at) AS decided_at,
	       NULL::jsonb AS result_json,
	       NULL::text AS result_key_id
	FROM secret_share_approvals ap
	JOIN secrets sec ON sec.id = ap.secret_id
	LEFT JOIN sessions rs ON rs.id = ap.sender_session_id
	LEFT JOIN agents ra ON ra.id = rs.agent_id
	LEFT JOIN machines rm ON rm.id = ra.machine_id
	LEFT JOIN users u ON u.id = ap.answered_by
	LEFT JOIN threads t ON t.id = sec.thread_id AND ` + uiUserSeesThreadSQL + `
	WHERE ap.owner_user_id = $1
	  AND ap.state <> 'pending'
	ORDER BY decided_at DESC, ap.secret_id DESC
	LIMIT $2
`

var forYouHistorySessionEndsBranchSQL = `
	SELECT 'session_end'::text AS kind,
	       str.id AS id,
	       str.state AS sub_state,
	       str.state AS raw_outcome,
	       ts.code AS title,
	       ''::text AS summary,
	       str.reason AS detail,
	       COALESCE(ra.name, '') AS actor_handle,
	       rm.name AS actor_machine,
	       COALESCE(rm.owner_user_id <> $1, FALSE) AS actor_hidden,
	       COALESCE(ra.id, 0)::bigint AS actor_id,
	       COALESCE(ra.agent_type, '') AS actor_type,
	       COALESCE(ra.user_id, rm.owner_user_id, str.owner_user_id)::bigint AS actor_owner_id,
	       ''::text AS actor_owner_name,
	       FALSE AS actor_is_guest,
	       rs.code AS actor_session_code,
	       rs.role AS actor_session_role,
	       NULLIF(ra.repo, '') AS actor_repo,
	       COALESCE(NULLIF(u.display_name, ''), u.login, '') AS decided_by,
	       COALESCE(str.answered_by = $1, FALSE) AS decided_by_me,
	       tm.id::bigint AS machine_id,
	       COALESCE(tm.name, '') AS machine_name,
	       ts.adapter AS tool,
	       NULL::bigint AS thread_id,
	       ''::text AS thread_subject,
	       NULL::text AS thread_content_key_id,
	       NULL::bigint AS thread_team_id,
	       ts.id::bigint AS session_id,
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
	       str.created_at AS created_at,
	       COALESCE(str.closed_at, str.created_at) AS decided_at,
	       NULL::jsonb AS result_json,
	       NULL::text AS result_key_id
	FROM session_termination_requests str
	JOIN sessions ts ON ts.id = str.target_session_id
	LEFT JOIN agents ta ON ta.id = ts.agent_id
	LEFT JOIN machines tm ON tm.id = ta.machine_id
	LEFT JOIN sessions rs ON rs.id = str.requester_session_id
	LEFT JOIN agents ra ON ra.id = rs.agent_id
	LEFT JOIN machines rm ON rm.id = ra.machine_id
	LEFT JOIN users u ON u.id = str.answered_by
	WHERE str.owner_user_id = $1
	  AND str.state <> 'pending'
	ORDER BY decided_at DESC, str.id DESC
	LIMIT $2
`
