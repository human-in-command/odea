package postgres

import "odea/shared/apiv3"

// The open-credit-sessions query of the worker repository, kept in its own file
// so worker_repo_credit.go stays under the architecture gate's line cap.

// listOpenCreditSessionsSQL gathers, for one owner, every open non-human session
// with its credit-switch lineage, handoff and termination state, message waits
// and launch origin. $2 is the chain-alive cutoff (now minus
// domain.ChainAliveMaxAge), $3 and $4 the spawn and terminate action types;
// the first-turn-over fragment is shared with FindAliveChainLaunch
// (firstTurnOverSQL).
var listOpenCreditSessionsSQL = `

		WITH RECURSIVE switched AS (
		    SELECT h.successor_session_id AS id
		    FROM handoffs h
		    WHERE h.successor_session_id IS NOT NULL
		      AND h.credit_switch
		    UNION
		    SELECT h.successor_session_id
		    FROM handoffs h
		    JOIN switched sw ON sw.id = h.session_id
		    WHERE h.successor_session_id IS NOT NULL
		)
		SELECT s.id, a.id, a.name, a.agent_type, m.id, m.name, m.owner_user_id,
		       COALESCE(NULLIF(u.display_name, ''), u.login, ''),
		       s.code, COALESCE(s.role, ''), s.adapter, s.tool_account_id, s.installation_id, COALESCE(s.model, ''), COALESCE(s.reasoning, ''),
		       COALESCE(a.repo, ''), COALESCE(s.cwd, ''), COALESCE(s.session_key, ''),
		       s.started_at,
		       own.at, waiting.since, waiting.thread_ids,
		       h.id, COALESCE(h.state, ''),
		       EXISTS (
		           SELECT 1 FROM handoffs hd
		           JOIN sessions succ ON succ.id = hd.successor_session_id
		           WHERE hd.session_id = s.id
		             AND hd.state = 'done'
		             AND succ.ended_at IS NULL
		       ),
		       s.id IN (SELECT id FROM switched),
		       EXISTS (
		           SELECT 1 FROM actions ta
		           WHERE ta.target_session_id = s.id
		             AND ta.type = $4
		             AND ta.state IN ('requested', 'in_progress')
		       ),
		       (SELECT COUNT(*)::int FROM handoffs ha
		        WHERE ha.session_id = s.id
		          AND ha.state = 'abandoned'
		          AND ha.trigger_kind = 'auto'),
		       (SELECT MAX(ha.abandoned_at) FROM handoffs ha
		        WHERE ha.session_id = s.id
		          AND ha.state = 'abandoned'
		          AND ha.trigger_kind = 'auto'),
		       (SELECT MAX(hg.requested_at) FROM handoffs hg
		        WHERE hg.trigger_kind = 'auto'
		          AND hg.owner_user_id = m.owner_user_id),
		       EXISTS (
		           SELECT 1
		           FROM thread_participants tp1
		           JOIN threads t ON t.id = tp1.thread_id
		           JOIN thread_participants tp2 ON tp2.thread_id = t.id
		           JOIN agents ah ON ah.id = tp2.agent_id
		           WHERE tp1.session_id = s.id
		             AND t.state = 'open'
		             AND ah.agent_type = 'human'
		       ),
		       EXISTS (
		           SELECT 1 FROM actions la
		           WHERE la.target_session_id = s.id
		             AND la.type = $3
		       ),
		       (SELECT la.origin_thread_id FROM actions la
		        WHERE la.target_session_id = s.id
		          AND la.type = $3
		        ORDER BY la.id DESC LIMIT 1),
		       latest_launch.parameters,
		       latest_launch.content_key_id,
		       COALESCE(latest_launch.owner_user_id, 0),
		       NOT ` +
	firstTurnOverSQL +
	`,
		       EXISTS (
		           SELECT 1 FROM actions la
		           WHERE la.target_session_id = s.id
		             AND la.type = $3
		             AND la.parameters->>'` + apiv3.ParamChoice + `' = 'odea'
		             AND (
		                 (la.state IN ('requested', 'in_progress') AND la.requested_at > $2)
		                 OR (
		                     la.state = 'done'
		                     AND NOT ` +
	firstTurnOverSQL +
	`
		                     AND s.started_at > $2
		                 )
		             )
		       ),
		       CASE WHEN s.delivery_blocked_author = 'turn' AND s.turn_failure_kind = 'quota'
		            THEN s.delivery_blocked_at END,
		       s.turn_wait_until,
		       ARRAY(
		           SELECT wt.id FROM thread_participants wtp
		           JOIN threads wt ON wt.id = wtp.thread_id
		           WHERE wtp.agent_id = a.id
		             AND (wtp.session_id IS NULL OR wtp.session_id = s.id)
		             AND wt.state = 'open'
		           ORDER BY wt.last_activity_at DESC, wt.id DESC
		           LIMIT 3
		       ),
		       spawn_launch.parameters,
		       spawn_launch.content_key_id,
		       COALESCE(spawn_launch.owner_user_id, 0),
		       spawn_launch.requester_session_id,
		       COALESCE(s.parent_outage_episode, '')
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN users u ON u.id = m.owner_user_id
		LEFT JOIN handoffs h ON h.session_id = s.id AND h.state IN ('handoff_note', 'launch')
		LEFT JOIN LATERAL (
		    SELECT la.parameters, la.content_key_id, ` + actionOwnerUserIDSQL("la") + ` AS owner_user_id,
		           la.requester_session_id
		    FROM actions la
		    WHERE la.target_session_id = s.id
		      AND la.type = $3
		    ORDER BY la.id DESC
		    LIMIT 1
		) latest_launch ON TRUE
		LEFT JOIN LATERAL (
		    SELECT la.parameters, la.content_key_id, ` + actionOwnerUserIDSQL("la") + ` AS owner_user_id,
		           la.requester_session_id
		    FROM actions la
		    WHERE (s.spawn_action_id IS NOT NULL AND la.id = s.spawn_action_id AND la.type = $3)
		       OR (s.spawn_action_id IS NULL AND la.target_session_id = s.id AND la.type = $3)
		    ORDER BY la.id DESC
		    LIMIT 1
		) spawn_launch ON TRUE
		LEFT JOIN LATERAL (
		    SELECT MAX(msg.created_at) AS at
		    FROM messages msg
		    WHERE msg.author_session = s.id
		      AND msg.deleted_at IS NULL
		      AND msg.kind <> 'system'
		) own ON TRUE
		LEFT JOIN LATERAL (
		    SELECT MAX(msg.created_at) AS since,
		           ARRAY_AGG(DISTINCT msg.thread_id) FILTER (WHERE tp.session_id = s.id) AS thread_ids
		    FROM thread_participants tp
		    JOIN threads t ON t.id = tp.thread_id
		    JOIN messages msg ON msg.thread_id = t.id
		    WHERE tp.agent_id = a.id
		      AND (tp.session_id IS NULL OR tp.session_id = s.id)
		      AND t.state = 'open'
		      AND msg.created_at > COALESCE(own.at, s.started_at)
		      AND msg.deleted_at IS NULL
		      AND (msg.kind <> 'system' OR msg.event = 'wake')
		      AND (msg.author_session IS NULL OR msg.author_session <> s.id)
		) waiting ON TRUE
		WHERE m.owner_user_id = $1
		  AND m.retired_at IS NULL
		  AND a.agent_type <> 'human'
		  AND s.ended_at IS NULL
		ORDER BY s.id DESC
	
`
