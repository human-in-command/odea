package postgres

import (
	"context"
	"fmt"
	"slices"
	"time"

	"odea/server/internal/domain"
	workerports "odea/server/internal/ports/worker"
	"odea/shared/apiv3"
)

// Kept apart so worker_repo_credit.go stays under the architecture gate's line cap.

// $2 is the chain-alive cutoff (now minus domain.ChainAliveMaxAge), $3 and $4 the spawn and terminate action types.
// The first-turn-over fragment is shared with FindAliveChainLaunch (firstTurnOverSQL).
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
		       own.at, COALESCE(s.lineage_id, 0),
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
		WHERE m.owner_user_id = $1
		  AND m.retired_at IS NULL
		  AND a.agent_type <> 'human'
		  AND s.ended_at IS NULL
		ORDER BY s.id DESC
	
`

func (r *WorkerRepo) fillCreditWaitingMessages(ctx context.Context, querier Querier, sessions []workerports.CreditSession, sessionLineage map[int64]int64) error {
	if len(sessions) == 0 {
		return nil
	}
	ids := make([]int64, len(sessions))
	cutoffs := make([]time.Time, len(sessions))
	byID := make(map[int64]*workerports.CreditSession, len(sessions))
	for i := range sessions {
		ids[i] = sessions[i].SessionID
		cutoffs[i] = sessions[i].StartedAt
		if sessions[i].LastOwnMessageAt != nil {
			cutoffs[i] = *sessions[i].LastOwnMessageAt
		}
		byID[sessions[i].SessionID] = &sessions[i]
	}
	rows, err := querier.Query(ctx, `
		SELECT s.id, msg.thread_id, COALESCE(tp.session_id = s.id, FALSE), msg.created_at,
		       COALESCE(msg.event, ''),
		       CASE WHEN msg.event = 'wake' THEN msg.event_data END,
		       CASE WHEN msg.event = 'wake' THEN msg.content_key_id END
		FROM unnest($1::bigint[], $2::timestamptz[]) AS target(session_id, cutoff)
		JOIN sessions s ON s.id = target.session_id
		JOIN thread_participants tp ON tp.agent_id = s.agent_id
		     AND (tp.session_id IS NULL OR tp.session_id = s.id)
		JOIN threads t ON t.id = tp.thread_id AND t.state = 'open'
		JOIN messages msg ON msg.thread_id = t.id
		     AND msg.created_at > target.cutoff
		     AND msg.deleted_at IS NULL
		     AND (msg.kind <> 'system' OR msg.event = 'wake')
		     AND COALESCE(msg.author_session, 0) <> s.id
	`, ids, cutoffs)
	if err != nil {
		return fmt.Errorf("list credit waiting messages: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			sessID, threadID int64
			direct           bool
			createdAt        time.Time
			event            string
			eventData        []byte
			keyID            *string
		)
		if err := rows.Scan(&sessID, &threadID, &direct, &createdAt, &event, &eventData, &keyID); err != nil {
			return fmt.Errorf("scan credit waiting message: %w", err)
		}
		reaches, err := r.wakeMessageReaches(threadID, event, keyID, eventData, sessionLineage[sessID])
		if err != nil {
			return err
		}
		if !reaches {
			continue
		}
		session := byID[sessID]
		if session.WaitingSince == nil || createdAt.After(*session.WaitingSince) {
			ts := createdAt
			session.WaitingSince = &ts
		}
		if direct && !slices.Contains(session.WaitingThreadIDs, threadID) {
			session.WaitingThreadIDs = append(session.WaitingThreadIDs, threadID)
		}
	}
	return rows.Err()
}

func (r *WorkerRepo) wakeMessageReaches(threadID int64, event string, keyID *string, eventData []byte, lineageID int64) (bool, error) {
	if event != string(domain.EventKindWake) {
		return true, nil
	}
	plain, err := r.crypto.openMessageEventData(threadID, keyID, eventData)
	if err != nil {
		return false, err
	}
	return domain.WakeReaches(event, plain, lineageID), nil
}
