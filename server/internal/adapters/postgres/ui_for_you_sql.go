package postgres

// forYouMainQuery loads guide check, requests, enrollments, handoffs, alerts, and drifts.
// Params: $1 userID, $2 silentCutoff, $3 unseenLimit, $4 includeAlerts, $5 nowUTC.
func forYouMainQuery() string {
	return `WITH for_you_requests AS (` + forYouMainRequestsCTESQL + `)` + forYouMainSelectHead + `
		FROM ( ` + forYouMainGuideRepliedSQL + ` ) AS guide_replied
		UNION ALL ` + forYouMainRequestSQL + `
		UNION ALL ` + forYouMainRequestRecipientSQL + `
		UNION ALL ` + forYouMainEnrollmentSQL + `
		UNION ALL ` + forYouMainHandoffSQL + `
		UNION ALL ` + forYouMainAlertAndDriftSQL + `
		ORDER BY section ASC, ord ASC`
}

const forYouMainSelectHead = `
		SELECT section, ord, id1, id2, id3, id4, opt1, i1, i2, i3,
		       b1, b2, b3, b4, ts1, ts2, ts3, ts4, ts5, ts6,
		       s1, s2, s3, s4, s5, s6, s7, s8, s9, s10, s11, s12, s13, s14, s15,
		       j1, j2, arr1, tk1`

const forYouMainGuideRepliedSQL = `
			SELECT 'guide_replied'::text AS section, 0::bigint AS ord,
			       0::bigint AS id1, 0::bigint AS id2, 0::bigint AS id3, 0::bigint AS id4, NULL::bigint AS opt1,
			       NULL::integer AS i1, NULL::integer AS i2, NULL::integer AS i3,
			       EXISTS (
			           SELECT 1
			           FROM messages m
			           JOIN agents au ON au.id = m.author_agent AND au.agent_type <> 'human'
			           JOIN thread_participants tp ON tp.thread_id = m.thread_id
			           JOIN agents ah ON ah.id = tp.agent_id AND ah.user_id = $1
			           WHERE m.kind IN ('message', 'request')
			       ) AS b1, FALSE AS b2, FALSE AS b3, FALSE AS b4,
			       NULL::timestamptz AS ts1, NULL::timestamptz AS ts2, NULL::timestamptz AS ts3,
			       NULL::timestamptz AS ts4, NULL::timestamptz AS ts5, NULL::timestamptz AS ts6,
			       NULL::text AS s1, NULL::text AS s2, NULL::text AS s3, NULL::text AS s4,
			       NULL::text AS s5, NULL::text AS s6, NULL::text AS s7, NULL::text AS s8,
			       NULL::text AS s9, NULL::text AS s10, NULL::text AS s11, NULL::text AS s12, NULL::text AS s13, NULL::text AS s14, NULL::text AS s15,
			       NULL::jsonb AS j1, NULL::jsonb AS j2, NULL::text[] AS arr1, NULL::text AS tk1`

var forYouMainRequestsCTESQL = `
			SELECT DISTINCT ON (m.id)
			       m.id AS mid, m.thread_id AS tid, t.subject, t.content_key_id AS thread_key_id, t.team_id,
			       COALESCE(aa.id, 0) AS aa_id, COALESCE(aa.agent_type, '') AS aa_type,
			       COALESCE(aa.user_id, am.owner_user_id, 0) AS author_owner,
			       COALESCE(NULLIF(au.display_name, ''), au.login, '') AS owner_name,
			       (gw.id IS NOT NULL) AS is_guest,
			       CASE WHEN aa.id IS NULL THEN '' WHEN gw.id IS NOT NULL THEN gw.name ELSE aa.name END AS author_name,
			       COALESCE(am.name, '') AS machine,
			       COALESCE(am.owner_user_id IS NOT NULL AND am.owner_user_id <> $1, FALSE) AS machine_hidden,
			       CASE
			         WHEN am.owner_user_id = $1 OR am.owner_user_id IS NULL THEN s.code
			         ELSE NULL
			       END AS code,
			       s.role,
			       CASE
			         WHEN am.owner_user_id = $1 OR am.owner_user_id IS NULL THEN NULLIF(aa.repo, '')
			         ELSE NULL
			       END AS repo,
			       m.content AS content,
			       m.summary, m.options, m.recommended, m.created_at,
			       rs.received_at, rs.started_at, rs.eta_minutes, qr.remind_at, m.confidences, m.stakes,
			       ps.display_name AS project_name, rc.slot, rc.color,
			       m.content_key_id, (m.answer_mode = 'each') AS is_each, m.answered_at, m.expires_at, m.urgency
			` + forYouQuestionJoinsSQL + `
			WHERE m.kind = 'request'
			  AND m.deleted_at IS NULL
			  AND m.withdrawn_at IS NULL
			  AND t.state = 'open'
			  AND ` + openRequestRowSQL("m", "rs") + `
			  AND ta.agent_type = 'human'
			  AND (ta.user_id = $1 OR (t.owner_user_id = $1 AND ta.user_id IS NULL))
			  AND ` + uiUserSeesThreadSQL + `
			ORDER BY m.id ASC, ta.id ASC
			LIMIT 100`

const forYouMainRequestSQL = `
		SELECT 'request'::text AS section,
		       row_number() OVER (ORDER BY req_src.mid ASC) AS ord,
		       req_src.mid AS id1, req_src.tid AS id2, req_src.aa_id AS id3, req_src.author_owner AS id4,
		       req_src.team_id AS opt1,
		       req_src.eta_minutes AS i1, req_src.recommended AS i2, req_src.slot AS i3,
		       req_src.is_guest AS b1, req_src.machine_hidden AS b2, req_src.is_each AS b3, FALSE AS b4,
		       req_src.created_at AS ts1, req_src.received_at AS ts2, req_src.started_at AS ts3,
		       req_src.remind_at AS ts4, req_src.answered_at AS ts5, req_src.expires_at AS ts6,
		       req_src.subject AS s1, req_src.aa_type AS s2, req_src.owner_name AS s3,
		       req_src.author_name AS s4, req_src.code AS s5, req_src.role AS s6,
		       req_src.repo AS s7, req_src.content AS s8, req_src.summary AS s9,
		       req_src.machine AS s10, req_src.stakes AS s11, req_src.project_name AS s12, req_src.color AS s13,
		       req_src.content_key_id AS s14, req_src.urgency AS s15,
		       req_src.options AS j1, req_src.confidences AS j2, NULL::text[] AS arr1, req_src.thread_key_id AS tk1
		FROM for_you_requests AS req_src`

const forYouMainRequestRecipientSQL = `
		SELECT 'request_recipient'::text AS section,
		       row_number() OVER (ORDER BY rs.message_id ASC, rs.id ASC) AS ord,
		       rs.message_id AS id1, rs.agent_id AS id2, req_src.tid AS id3, 0::bigint AS id4,
		       COALESCE(a.user_id, mach.owner_user_id) AS opt1,
		       NULL::integer AS i1, NULL::integer AS i2, NULL::integer AS i3,
		       FALSE AS b1, FALSE AS b2, FALSE AS b3, FALSE AS b4,
		       rs.done_at AS ts1, rs.answered_at AS ts2, rs.left_at AS ts3,
		       NULL::timestamptz AS ts4, NULL::timestamptz AS ts5, NULL::timestamptz AS ts6,
		       a.name AS s1, COALESCE(NULLIF(u.display_name, ''), u.login, a.name) AS s2,
		       a.agent_type AS s3, rs.result AS s4, rs.answer_text AS s5,
		       NULL::text AS s6, NULL::text AS s7, NULL::text AS s8, NULL::text AS s9,
		       NULL::text AS s10, NULL::text AS s11, NULL::text AS s12, NULL::text AS s13, NULL::text AS s14, NULL::text AS s15,
		       rs.answer_options AS j1, NULL::jsonb AS j2, NULL::text[] AS arr1, rs.content_key_id AS tk1
		FROM for_you_requests req_src
		JOIN request_statuses rs ON rs.message_id = req_src.mid
		JOIN agents a ON a.id = rs.agent_id
		LEFT JOIN machines mach ON mach.id = a.machine_id
		LEFT JOIN users u ON u.id = COALESCE(a.user_id, mach.owner_user_id)`

const forYouMainEnrollmentSQL = `
		SELECT 'enrollment'::text AS section,
		       row_number() OVER (ORDER BY enr_src.requested_at DESC) AS ord,
		       enr_src.id AS id1, 0::bigint AS id2, 0::bigint AS id3, 0::bigint AS id4,
		       enr_src.owner_user_id AS opt1,
		       enr_src.interval_seconds AS i1, enr_src.polls_count AS i2, NULL::integer AS i3,
		       enr_src.replace_active AS b1, FALSE AS b2, FALSE AS b3, FALSE AS b4,
		       enr_src.requested_at AS ts1, enr_src.expires_at AS ts2, enr_src.last_poll_at AS ts3,
		       enr_src.decided_at AS ts4, enr_src.delivered_at AS ts5, NULL::timestamptz AS ts6,
		       enr_src.device_code_hash AS s1, enr_src.user_code AS s2, enr_src.machine_name AS s3,
		       enr_src.account AS s4, enr_src.kind AS s5, enr_src.state AS s6,
		       enr_src.requested_ip AS s7, enr_src.decided_by AS s8, enr_src.decision_note AS s9,
		       NULL::text AS s10, NULL::text AS s11, NULL::text AS s12, NULL::text AS s13, NULL::text AS s14, NULL::text AS s15,
		       NULL::jsonb AS j1, NULL::jsonb AS j2, NULL::text[] AS arr1, NULL::text AS tk1
		FROM (
			SELECT id, owner_user_id, device_code_hash, user_code, machine_name,
			       account, kind, state, requested_at, expires_at, requested_ip,
			       interval_seconds, last_poll_at, polls_count, decided_at,
			       decided_by, decision_note, replace_active, delivered_at
			FROM enrollments
			WHERE owner_user_id = $1 AND state = 'pending' AND expires_at > $5
			ORDER BY requested_at DESC
			LIMIT 50
		) AS enr_src`

const forYouMainHandoffSQL = `
		SELECT 'handoff'::text AS section,
		       row_number() OVER (ORDER BY ho_src.requested_at DESC) AS ord,
		       ho_src.id AS id1, ho_src.session_id AS id2, ho_src.action_id AS id3, 0::bigint AS id4,
		       ho_src.successor_session_id AS opt1,
		       NULL::integer AS i1, NULL::integer AS i2, NULL::integer AS i3,
		       ho_src.session_ended AS b1, ho_src.later_handoff_succeeded AS b2,
		       ho_src.successor_ended AS b3, ho_src.successor_worked AS b4,
		       ho_src.requested_at AS ts1, ho_src.abandoned_at AS ts2, ho_src.done_at AS ts3,
		       ho_src.seen_at AS ts4, NULL::timestamptz AS ts5, NULL::timestamptz AS ts6,
		       ho_src.code AS s1, ho_src.state AS s2, ho_src.trigger_kind AS s3, ho_src.reason AS s4,
		       ho_src.abandon_cause AS s5, ho_src.requester AS s6, ho_src.previous_name AS s7,
		       ho_src.successor_code AS s8, ho_src.successor_name AS s9, NULL::text AS s10, NULL::text AS s11, NULL::text AS s12, NULL::text AS s13, NULL::text AS s14, NULL::text AS s15,
		       NULL::jsonb AS j1, NULL::jsonb AS j2, NULL::text[] AS arr1, ho_src.content_key_id AS tk1
		FROM (
			` + forYouUnseenHandoffsQuery + `
		) AS ho_src`

const forYouMainAlertAndDriftSQL = `
		SELECT 'alert'::text AS section,
		       row_number() OVER (ORDER BY alert_src.created_at DESC) AS ord,
		       alert_src.id AS id1, alert_src.repository_id AS id2, 0::bigint AS id3, 0::bigint AS id4,
		       NULL::bigint AS opt1,
		       alert_src.base_version AS i1, alert_src.new_version AS i2, NULL::integer AS i3,
		       alert_src.all_spaces AS b1, FALSE AS b2, FALSE AS b3, FALSE AS b4,
		       alert_src.created_at AS ts1, NULL::timestamptz AS ts2, NULL::timestamptz AS ts3,
		       NULL::timestamptz AS ts4, NULL::timestamptz AS ts5, NULL::timestamptz AS ts6,
		       alert_src.canonical_key AS s1, alert_src.display_name AS s2, alert_src.kind AS s3,
		       alert_src.actor_label AS s4, alert_src.reason AS s5,
		       NULL::text AS s6, NULL::text AS s7, NULL::text AS s8, NULL::text AS s9,
		       NULL::text AS s10, NULL::text AS s11, NULL::text AS s12, NULL::text AS s13, NULL::text AS s14, NULL::text AS s15,
		       NULL::jsonb AS j1, NULL::jsonb AS j2, alert_src.spaces AS arr1, NULL::text AS tk1
		FROM (
			SELECT a.id, a.repository_id, r.canonical_key, r.display_name,
			       ARRAY(SELECT s.key FROM repository_spaces rs JOIN spaces s ON s.id = rs.space_id WHERE rs.repository_id = r.id ORDER BY s.key ASC) AS spaces,
			       r.all_spaces,
			       a.kind, a.base_version, a.new_version, a.actor_label, a.reason, a.created_at
			FROM repository_alerts a
			JOIN repositories r ON r.id = a.repository_id
			WHERE $4 AND a.owner_user_id = $1 AND a.resolved_at IS NULL
			ORDER BY a.created_at DESC
			LIMIT 100
		) AS alert_src
		UNION ALL
		SELECT 'drift'::text AS section,
		       row_number() OVER (ORDER BY drift_src.detected_at DESC) AS ord,
		       drift_src.id AS id1, drift_src.repository_id AS id2, drift_src.machine_id AS id3, 0::bigint AS id4,
		       NULL::bigint AS opt1,
		       NULL::integer AS i1, NULL::integer AS i2, NULL::integer AS i3,
		       drift_src.all_spaces AS b1, FALSE AS b2, FALSE AS b3, FALSE AS b4,
		       drift_src.detected_at AS ts1, NULL::timestamptz AS ts2, NULL::timestamptz AS ts3,
		       NULL::timestamptz AS ts4, NULL::timestamptz AS ts5, NULL::timestamptz AS ts6,
		       drift_src.canonical_key AS s1, drift_src.display_name AS s2, drift_src.machine_name AS s3,
		       drift_src.kind AS s4, drift_src.subject AS s5, drift_src.summary AS s6,
		       NULL::text AS s7, NULL::text AS s8, NULL::text AS s9, NULL::text AS s10,
		       NULL::text AS s11, NULL::text AS s12, NULL::text AS s13, NULL::text AS s14, NULL::text AS s15,
		       NULL::jsonb AS j1, NULL::jsonb AS j2, drift_src.spaces AS arr1, NULL::text AS tk1
		FROM (
			SELECT d.id, d.repository_id, r.canonical_key, r.display_name,
			       ARRAY(SELECT s.key FROM repository_spaces rs JOIN spaces s ON s.id = rs.space_id WHERE rs.repository_id = r.id ORDER BY s.key ASC) AS spaces,
			       r.all_spaces,
			       d.machine_id, m.name AS machine_name, d.kind, d.subject, d.summary, d.detected_at
			FROM repository_drifts d
			JOIN repositories r ON r.id = d.repository_id
			JOIN machines m ON m.id = d.machine_id
			WHERE $4 AND d.owner_user_id = $1 AND d.resolved_at IS NULL
			ORDER BY d.detected_at DESC
			LIMIT 100
		) AS drift_src`

// forYouSectionsQuery loads non-thread sections, join requests, and permissions ($1 userID, $2 joinSince, $3 now, $4-$6 wait card, consent state and action types).
func forYouSectionsQuery() string {
	return forYouSectionsDisconnectInviteSQL + `
		UNION ALL ` + forYouSectionsGatewaySQL() + `
		UNION ALL ` + forYouSectionsLoginFactorSQL + `
		UNION ALL ` + forYouSectionsJoinRequestSQL() + `
		UNION ALL ` + forYouSectionsPermissionSQL + `
		UNION ALL ` + forYouSectionsWaitCardSQL() + `
		UNION ALL ` + forYouSectionsConsentSQL() + `
		UNION ALL ` + forYouSectionsRepoColorSQL + `
		ORDER BY section ASC, ord ASC`
}

const forYouSectionsSelectHead = `
		SELECT section, ord, id, ref1, ref2, ref3, opt1, opt2, int_val, ts, ts2, ts3, b1, b2,
		       s1, s2, s3, s4, s5, s6, s7, s8, s9, s10, s11, j1, j2, tk1, tk2`

const forYouSectionsDisconnectInviteSQL = forYouSectionsSelectHead + `
		FROM (
			SELECT 'disconnect'::text AS section,
			       row_number() OVER (ORDER BY COALESCE(tc.since, tc.updated_at) ASC, tc.machine_id ASC) AS ord,
			       tc.machine_id AS id,
			       0::bigint AS ref1, 0::bigint AS ref2, 0::bigint AS ref3,
			       NULL::bigint AS opt1, NULL::bigint AS opt2, 0 AS int_val,
			       COALESCE(tc.since, tc.updated_at) AS ts, NULL::timestamptz AS ts2, NULL::timestamptz AS ts3,
			       tc.reconnect AS b1, FALSE AS b2,
			       m.name AS s1, tc.tool AS s2, COALESCE(tc.reason, '') AS s3,
			       '' AS s4, '' AS s5, '' AS s6,
			       NULL::text AS s7, NULL::text AS s8, NULL::text AS s9, '' AS s10, '' AS s11,
			       NULL::jsonb AS j1, NULL::jsonb AS j2, NULL::text AS tk1, NULL::text AS tk2
			FROM tool_connections tc
			JOIN machines m ON m.id = tc.machine_id
			WHERE ` + toolOutageSQL + `
			  AND m.owner_user_id = $1
			ORDER BY COALESCE(tc.since, tc.updated_at) ASC, tc.machine_id ASC
			LIMIT 50
		) AS disconn
		UNION ALL ` + forYouSectionsSelectHead + `
		FROM (
			SELECT 'invite'::text AS section,
			       row_number() OVER (ORDER BY p.created_at DESC, p.id DESC) AS ord,
			       p.id, p.thread_id AS ref1, p.team_id AS ref2, p.target_agent_id AS ref3,
			       p.target_session_id AS opt1, NULL::bigint AS opt2, 0 AS int_val,
			       p.created_at AS ts, NULL::timestamptz AS ts2, NULL::timestamptz AS ts3,
			       FALSE AS b1, FALSE AS b2,
			       th.subject AS s1, tm.name AS s2, p.reason AS s3,
			       a.name AS s4, m.name AS s5, p.requester_handle AS s6,
			       NULL::text AS s7, NULL::text AS s8, NULL::text AS s9, '' AS s10, '' AS s11,
			       NULL::jsonb AS j1, NULL::jsonb AS j2, th.content_key_id AS tk1, p.content_key_id AS tk2
			FROM pending_agent_invites p
			JOIN threads th ON th.id = p.thread_id
			JOIN teams tm ON tm.id = p.team_id
			JOIN agents a ON a.id = p.target_agent_id
			JOIN machines m ON m.id = a.machine_id
			WHERE p.owner_user_id = $1
			  AND p.state = 'pending'
			  AND th.state <> 'archived'
			ORDER BY p.created_at DESC, p.id DESC
			LIMIT 50
		) AS invites`

func forYouSectionsGatewaySQL() string {
	return forYouSectionsSelectHead + `
		FROM (
			SELECT 'gateway'::text AS section,
			       row_number() OVER (ORDER BY g.created_at DESC, g.id DESC) AS ord,
			       g.id, g.thread_id AS ref1, COALESCE(g.target_gateway_id, 0) AS ref2, 0::bigint AS ref3,
			       gw.read_up_to AS opt1, NULL::bigint AS opt2, g.duration_h AS int_val,
			       g.created_at AS ts, NULL::timestamptz AS ts2, NULL::timestamptz AS ts3,
			       g.include_history AS b1, (g.target_gateway_id IS NOT NULL) AS b2,
			       th.subject AS s1, g.name AS s2, g.permissions AS s3,
			       g.requester_handle AS s4, g.action AS s5, '' AS s6,
			       NULL::text AS s7, NULL::text AS s8, NULL::text AS s9, '' AS s10, '' AS s11,
			       NULL::jsonb AS j1, NULL::jsonb AS j2, th.content_key_id AS tk1, NULL::text AS tk2
			FROM gateway_proposals g
			JOIN threads th ON th.id = g.thread_id
			LEFT JOIN gateways gw ON gw.id = g.target_gateway_id
			WHERE g.state = 'pending'
			  AND th.state <> 'archived'
			  AND ` + uiUserSeesThreadAliasSQL("th") + `
			ORDER BY g.created_at DESC, g.id DESC
			LIMIT 50
		) AS gateways`
}

const forYouSectionsLoginFactorSQL = forYouSectionsSelectHead + `
		FROM (
			SELECT 'login'::text AS section,
			       row_number() OVER (ORDER BY at DESC, id DESC) AS ord,
			       id, 0::bigint AS ref1, 0::bigint AS ref2, 0::bigint AS ref3,
			       NULL::bigint AS opt1, NULL::bigint AS opt2, 0 AS int_val,
			       at AS ts, NULL::timestamptz AS ts2, NULL::timestamptz AS ts3,
			       ok AS b1, new_ip AS b2,
			       COALESCE(ip, '') AS s1, COALESCE(origin, '') AS s2, COALESCE(browser, '') AS s3,
			       COALESCE(method, '') AS s4, '' AS s5, '' AS s6,
			       NULL::text AS s7, NULL::text AS s8, NULL::text AS s9, '' AS s10, '' AS s11,
			       NULL::jsonb AS j1, NULL::jsonb AS j2, NULL::text AS tk1, NULL::text AS tk2
			FROM ui_logins
			WHERE user_id = $1 AND ok = TRUE AND new_ip = TRUE AND seen_at IS NULL
			ORDER BY at DESC, id DESC
			LIMIT 20
		) AS logins
		UNION ALL ` + forYouSectionsSelectHead + `
		FROM (
			SELECT 'factor'::text AS section,
			       row_number() OVER (ORDER BY at DESC, id DESC) AS ord,
			       id, 0::bigint AS ref1, 0::bigint AS ref2, 0::bigint AS ref3,
			       NULL::bigint AS opt1, NULL::bigint AS opt2, 0 AS int_val,
			       at AS ts, NULL::timestamptz AS ts2, NULL::timestamptz AS ts3,
			       FALSE AS b1, FALSE AS b2,
			       COALESCE(ip, '') AS s1, COALESCE(origin, '') AS s2, COALESCE(browser, '') AS s3,
			       action AS s4, kind AS s5, COALESCE(label, '') AS s6,
			       NULL::text AS s7, NULL::text AS s8, NULL::text AS s9, '' AS s10, '' AS s11,
			       NULL::jsonb AS j1, NULL::jsonb AS j2, NULL::text AS tk1, NULL::text AS tk2
			FROM ui_factor_alerts
			WHERE user_id = $1 AND seen_at IS NULL
			ORDER BY at DESC, id DESC
			LIMIT 20
		) AS factors`

func forYouSectionsJoinRequestSQL() string {
	return `
		SELECT 'join_request'::text AS section,
		       row_number() OVER (ORDER BY jr_src.thread_id, jr_src.sid_key, jr_src.agent_id) AS ord,
		       jr_src.id, jr_src.thread_id AS ref1, jr_src.agent_id AS ref2, jr_src.thread_owner_id AS ref3,
		       jr_src.team_id AS opt1, jr_src.owner_user_id AS opt2, 0 AS int_val,
		       jr_src.created_at AS ts, NULL::timestamptz AS ts2, NULL::timestamptz AS ts3,
		       jr_src.viewer_is_member AS b1, FALSE AS b2,
		       jr_src.subject AS s1, jr_src.agent_name AS s2, jr_src.agent_type AS s3,
		       jr_src.machine_name AS s4, jr_src.owner_name AS s5, jr_src.reason AS s6,
		       jr_src.code AS s7, jr_src.role AS s8, jr_src.repo AS s9, jr_src.scope AS s10, jr_src.team_visibility AS s11,
		       NULL::jsonb AS j1, NULL::jsonb AS j2, jr_src.thread_key_id AS tk1, jr_src.entry_key_id AS tk2
		FROM (
			SELECT DISTINCT ON (er.thread_id, COALESCE(er.session_id, 0), er.agent_id)
			       er.id, er.thread_id, COALESCE(er.session_id, 0) AS sid_key, t.subject, t.content_key_id AS thread_key_id, er.content_key_id AS entry_key_id, t.team_id,
			       a.id AS agent_id, a.name AS agent_name, a.agent_type, m.name AS machine_name,
			       m.owner_user_id, COALESCE(NULLIF(ou.display_name, ''), ou.login, '') AS owner_name,
			       s.code, s.role, ` + uiSessionRepoSQLExpr("NULL") + ` AS repo,
			       COALESCE(er.reason, '') AS reason, er.created_at,
			       t.scope, COALESCE(t.owner_user_id, 0) AS thread_owner_id,
			       COALESCE(t.team_visibility, 'team') AS team_visibility,
			       EXISTS (
			           SELECT 1
			           FROM team_members tm
			           JOIN teams team ON team.id = tm.team_id
			           LEFT JOIN memberships mb ON mb.organization_id = team.organization_id AND mb.user_id = tm.user_id
			           WHERE tm.team_id = t.team_id AND tm.user_id = $1 AND COALESCE(mb.role, 'member') <> 'guest'
			       ) AS viewer_is_member
			FROM entry_requests er
			JOIN threads t ON t.id = er.thread_id
			JOIN agents a ON a.id = er.agent_id
			JOIN machines m ON m.id = a.machine_id
			LEFT JOIN users ou ON ou.id = m.owner_user_id
			LEFT JOIN sessions s ON s.id = er.session_id
			WHERE ` + uiUserSeesThreadSQL + `
			  AND t.state <> 'archived'
			  AND er.created_at >= $2
			  AND er.resolved_at IS NULL
			  AND (er.session_id IS NULL OR s.ended_at IS NULL)
			  AND NOT EXISTS (
			    SELECT 1 FROM thread_participants tp
			    WHERE tp.thread_id = er.thread_id
			      AND ((er.session_id IS NOT NULL AND tp.session_id = er.session_id)
			           OR (er.session_id IS NULL AND tp.agent_id = er.agent_id))
			  )
			ORDER BY er.thread_id, COALESCE(er.session_id, 0), er.agent_id, er.created_at DESC
			LIMIT 50
		) AS jr_src`
}

const forYouSectionsPermissionSQL = forYouSectionsSelectHead + `
		FROM (
			SELECT 'permission'::text AS section,
			       row_number() OVER (ORDER BY COALESCE(pr.since, pr.created_at) ASC, pr.id ASC) AS ord,
			       pr.id, pr.session_id AS ref1, m.owner_user_id AS ref2, 0::bigint AS ref3,
			       NULL::bigint AS opt1, NULL::bigint AS opt2, 0 AS int_val,
			       pr.since AS ts, pr.expires_on AS ts2, pr.created_at AS ts3,
			       pr.input_truncated AS b1, FALSE AS b2,
			       pr.request_id AS s1, pr.kind AS s2, COALESCE(pr.tool, '') AS s3,
			       COALESCE(pr.input_sha256, '') AS s4, pr.state AS s5, s.code AS s6,
			       s.role AS s7, a.name || '@' || m.name AS s8, COALESCE(a.agent_type, '') AS s9,
			       COALESCE(a.repo, '') AS s10, m.name AS s11,
			       pr.input AS j1, pr.options AS j2, NULL::text AS tk1, pr.content_key_id AS tk2
			FROM permission_requests pr
			JOIN sessions s ON s.id = pr.session_id
			JOIN agents a ON a.id = s.agent_id
			JOIN machines m ON m.id = pr.machine_id
			WHERE pr.state = 'open'
			  AND pr.decided_at IS NULL
			  AND s.ended_at IS NULL
			  AND (pr.expires_on IS NULL OR pr.expires_on > $3)
			  AND m.owner_user_id = $1
			ORDER BY COALESCE(pr.since, pr.created_at) ASC, pr.id ASC
			LIMIT 50
		) AS perms`

// forYouSessionCardsQuery loads open compactions and measured context sessions ($1 userID, $2 ActionTypeSessionCompact).
func forYouSessionCardsQuery() string {
	return `
		WITH comp AS (
			SELECT 'compaction'::text AS section,
			       row_number() OVER (ORDER BY act.requested_at ASC, act.id ASC) AS ord,
			       act.id AS action_id, s.id AS session_id, act.type AS action_type,
			       act.state AS action_state, act.requester_handle, act.parameters, act.content_key_id AS parameters_key_id,
			       ` + actionOwnerUserIDSQL("act") + ` AS action_owner_user_id,
			       s.code AS session_code, s.role AS session_role, a.name || '@' || m.name AS handle,
			       '' AS repo, m.id AS machine_id, a.agent_type, s.model, s.last_seen_at,
			       act.requested_at,
			       sm.context_used, sm.context_max, sm.nature, sm.metric_state,
			       sm.metric_reason, sm.measured_at, sm.measured_for
			FROM actions act
			JOIN sessions s ON s.id = act.target_session_id
			JOIN agents a ON a.id = s.agent_id
			JOIN machines m ON m.id = a.machine_id
			LEFT JOIN session_metrics sm ON sm.session_id = s.id
			WHERE act.type = $2
			  AND act.finished_at IS NULL
			  AND s.ended_at IS NULL
			  AND m.owner_user_id = $1
			ORDER BY act.requested_at ASC, act.id ASC
			LIMIT 50
		), ctx_sess AS (
			SELECT 'context'::text AS section,
			       row_number() OVER (ORDER BY s.id ASC) AS ord,
			       0::bigint AS action_id, s.id AS session_id, '' AS action_type,
			       '' AS action_state, '' AS requester_handle, NULL::jsonb AS parameters, NULL::text AS parameters_key_id,
			       0::bigint AS action_owner_user_id,
			       s.code AS session_code, s.role AS session_role, a.name || '@' || m.name AS handle,
			       ` + uiSessionRepoSQLExpr("''") + ` AS repo, m.id AS machine_id, a.agent_type,
			       s.model, s.last_seen_at,
			       NULL::timestamptz AS requested_at,
			       sm.context_used, sm.context_max, sm.nature, sm.metric_state,
			       sm.metric_reason, sm.measured_at, sm.measured_for
			FROM session_metrics sm
			JOIN sessions s ON s.id = sm.session_id
			JOIN agents a ON a.id = s.agent_id
			JOIN machines m ON m.id = a.machine_id
			WHERE s.ended_at IS NULL
			  AND sm.context_used IS NOT NULL
			  AND m.owner_user_id = $1
			LIMIT 200
		)
		SELECT comp.*, NULL::jsonb AS capabilities FROM comp
		UNION ALL
		SELECT ctx_sess.*, NULL::jsonb FROM ctx_sess
		UNION ALL
		SELECT 'models'::text, row_number() OVER (), 0::bigint, 0::bigint, '', '', '',
		       ` + installationDeclaredModelsSQL + `, NULL::text, 0::bigint,
		       '', NULL::text, '', '', i.machine_id, LOWER(i.tool),
		       NULL::text, 'epoch'::timestamptz, NULL::timestamptz, NULL::integer, NULL::integer, NULL::text, NULL::text,
		       NULL::text, NULL::timestamptz, NULL::timestamptz, i.capabilities::jsonb
		FROM installations i
		WHERE i.machine_id IN (SELECT machine_id FROM comp UNION SELECT machine_id FROM ctx_sess)
		ORDER BY section ASC, ord ASC
	`
}

// forYouOpenThreadCardsQuery loads open threads, wakeups, last visible messages, and excerpts ($1 userID).
func forYouOpenThreadCardsQuery() string {
	return `
		WITH open_threads AS (
			SELECT t.id, t.subject, t.content_key_id, t.state, t.last_activity_at, t.goal AS goal,
			       COALESCE(t.last_message_id, 0) AS last_message_id,
			       tp.kind AS pin_kind, tp.note AS pin_note, tp.content_key_id AS pin_key_id, tp.pinned_at,
			       t.scope,
			       EXISTS (
			           SELECT 1
			           FROM thread_participants mp
			           JOIN agents ma ON ma.id = mp.agent_id
			           LEFT JOIN sessions ms ON ms.id = mp.session_id
			           WHERE mp.thread_id = t.id
			             AND ma.user_id = $1
			             AND ma.agent_type = 'human'
			             AND (mp.session_id IS NULL OR ms.ended_at IS NULL)
			       ) AS me_participant,
			       row_number() OVER (ORDER BY t.last_activity_at DESC, t.id DESC) AS ord
			FROM threads t
			LEFT JOIN thread_pins tp ON tp.thread_id = t.id AND tp.user_id = $1
			WHERE t.state = 'open'
			  AND ` + uiUserSeesThreadSQL + `
			ORDER BY t.last_activity_at DESC, t.id DESC
			LIMIT 200
		)
		SELECT 'thread'::text AS section, ot.ord, ot.id AS tid, ot.last_message_id AS msg_id,
		       0::bigint AS id1, 0::bigint AS id2, 0::bigint AS id3, 0::bigint AS id4,
		       ot.me_participant AS b1,
		       ot.last_activity_at AS ts1, ot.pinned_at AS ts2,
		       ot.subject AS s1, ot.state AS s2, ot.goal AS s3, ot.pin_kind AS s4,
		       ot.pin_note AS s5, ot.scope AS s6, ot.content_key_id AS s7, ot.pin_key_id AS s8, NULL::text AS s9
		FROM open_threads ot
		UNION ALL
		SELECT 'wakeup'::text AS section, w.ord, w.thread_id AS tid, 0::bigint AS msg_id,
		       0::bigint AS id1, 0::bigint AS id2, 0::bigint AS id3, 0::bigint AS id4,
		       (w.interval_seconds IS NOT NULL OR w.days IS NOT NULL) AS b1,
		       w.next_fire_at AS ts1, NULL::timestamptz AS ts2,
		       w.body AS s1, w.content_key_id AS s2, NULL::text AS s3, NULL::text AS s4,
		       NULL::text AS s5, NULL::text AS s6, NULL::text AS s7, NULL::text AS s8, NULL::text AS s9
		FROM (
			SELECT DISTINCT ON (w.thread_id) ot.ord, w.thread_id, w.next_fire_at, w.body, w.content_key_id, w.interval_seconds, w.days
			FROM wakeups w
			JOIN open_threads ot ON ot.id = w.thread_id
			WHERE w.state = 'active' AND w.next_fire_at IS NOT NULL
			ORDER BY w.thread_id, w.next_fire_at ASC, w.id ASC
		) w
		UNION ALL
		SELECT 'last_vis'::text AS section, ot.ord, ot.id AS tid, m.id AS msg_id,
		       COALESCE(a.id, 0) AS id1, COALESCE(a.user_id, mach.owner_user_id, 0) AS id2,
		       0::bigint AS id3, 0::bigint AS id4,
		       FALSE AS b1,
		       NULL::timestamptz AS ts1, NULL::timestamptz AS ts2,
		       m.kind AS s1,
		       COALESCE(mach.name, '') AS s2,
		       COALESCE(a.name, '') AS s3, COALESCE(a.agent_type, '') AS s4,
		       NULL::text AS s5, NULL::text AS s6, NULL::text AS s7, NULL::text AS s8, NULL::text AS s9
		FROM open_threads ot
		JOIN LATERAL (
			SELECT id, kind, author_agent
			FROM messages
			WHERE thread_id = ot.id
			  AND deleted_at IS NULL
			  AND archived_at IS NULL
			  AND NOT (
			      kind = 'system'
			      AND event = 'goal'
			      AND event_data->>'confirmed' = 'true'
			  )
			ORDER BY id DESC
			LIMIT 1
		) m ON true
		LEFT JOIN agents a ON a.id = m.author_agent
		LEFT JOIN machines mach ON mach.id = a.machine_id
		UNION ALL
		SELECT 'excerpt'::text AS section,
		       row_number() OVER (ORDER BY ot.id ASC, m.id DESC) AS ord,
		       ot.id AS tid, m.id AS msg_id,
		       a.id AS id1, COALESCE(a.user_id, mach.owner_user_id, 0) AS id2,
		       COALESCE(aa.message_id, 0) AS id3, COALESCE(m.reply_to, 0) AS id4,
		       (m.reply_to IS NOT NULL AND m.reply_to_attachment_id IS NOT NULL) AS b1,
		       m.created_at AS ts1, NULL::timestamptz AS ts2,
		       COALESCE(mach.name, '') AS s1,
		       a.name AS s2, s.code AS s3, s.role AS s4, a.agent_type AS s5,
		       ` + uiSessionRepoSQLExpr("'aucun'") + ` AS s6,
		       m.summary AS s7, m.content AS s8, m.content_key_id AS s9
		FROM open_threads ot
		JOIN LATERAL (
			SELECT id, author_agent, author_session, summary, content, content_key_id, created_at, reply_to, reply_to_attachment_id
			FROM messages
			WHERE thread_id = ot.id AND kind != 'system' AND deleted_at IS NULL AND archived_at IS NULL
			ORDER BY id DESC
			LIMIT 3
		) m ON true
		JOIN agents a ON a.id = m.author_agent
		JOIN machines mach ON mach.id = a.machine_id
		LEFT JOIN sessions s ON s.id = m.author_session
		LEFT JOIN auto_answers aa ON aa.answer_message_id = m.id AND aa.status IN ('sent', 'corrected')
		ORDER BY section ASC, ord ASC
	`
}
