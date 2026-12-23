package postgres

import (
	"context"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

var _ messagingports.ThreadActivityRepository = (*MessagingRepo)(nil)

func (r *MessagingRepo) ListOpenActivitySessions(ctx context.Context, viewerUserID int64) ([]messagingports.OpenActivitySessionRow, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT s.id, s.agent_id, s.code, COALESCE(s.role, ''), a.name,
		       COALESCE(NULLIF(a.repo, ''), 'aucun'),
		       s.relaunch_of
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		WHERE s.ended_at IS NULL
		  AND a.agent_type <> 'human'
		  AND ($1::bigint <= 0 OR COALESCE(a.user_id, m.owner_user_id, 0) = $1)
	`, viewerUserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []messagingports.OpenActivitySessionRow
	for rows.Next() {
		var row messagingports.OpenActivitySessionRow
		if scanErr := rows.Scan(&row.ID, &row.AgentID, &row.Code, &row.Role, &row.AgentName, &row.Repo, &row.RelaunchOf); scanErr == nil {
			out = append(out, row)
		}
	}
	return out, nil
}

func (r *MessagingRepo) ListSpawnActionEdges(ctx context.Context, openSessionIDs []int64) ([]messagingports.SpawnActionEdgeRow, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT requester_session_id,
		       target_session_id,
		       CASE
		         WHEN result IS NOT NULL AND (result->>'session_id') ~ '^[0-9]+$'
		         THEN (result->>'session_id')::bigint
		         ELSE NULL
		       END AS result_session_id,
		       origin_thread_id
		FROM actions
		WHERE type = $2
		  AND state IN ('requested', 'in_progress', 'done')
		  AND (
		    target_session_id = ANY($1::bigint[])
		    OR requester_session_id = ANY($1::bigint[])
		    OR (
		      result IS NOT NULL
		      AND (result->>'session_id') ~ '^[0-9]+$'
		      AND (result->>'session_id')::bigint = ANY($1::bigint[])
		    )
		  )
	`, openSessionIDs, domain.ActionTypeSessionSpawn)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []messagingports.SpawnActionEdgeRow
	for rows.Next() {
		var row messagingports.SpawnActionEdgeRow
		if scanErr := rows.Scan(&row.RequesterSessionID, &row.TargetSessionID, &row.ResultSessionID, &row.OriginThreadID); scanErr == nil {
			out = append(out, row)
		}
	}
	return out, nil
}

func (r *MessagingRepo) ListRelevantThreadNodes(ctx context.Context, reqTIDs, openSessionIDs, openAgentIDs []int64) ([]messagingports.RelevantThreadNodeRow, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		WITH RECURSIVE relevant_threads AS (
		    SELECT t.id, t.refers_to
		    FROM threads t
		    WHERE t.state = 'open'
		      AND (
		        t.id = ANY($1::bigint[])
		        OR EXISTS (
		            SELECT 1 FROM thread_participants tp
		            WHERE tp.thread_id = t.id
		              AND (
		                tp.session_id = ANY($2::bigint[])
		                OR (tp.session_id IS NULL AND tp.agent_id = ANY($3::bigint[]))
		              )
		        )
		      )
		    UNION
		    SELECT p.id, p.refers_to
		    FROM threads p
		    JOIN relevant_threads rt ON rt.refers_to = p.id
		    WHERE p.state = 'open'
		)
		SELECT rt.id, rt.refers_to, tp.agent_id, tp.session_id, a.agent_type
		FROM relevant_threads rt
		LEFT JOIN thread_participants tp ON tp.thread_id = rt.id
		LEFT JOIN agents a ON a.id = tp.agent_id
	`, reqTIDs, openSessionIDs, openAgentIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []messagingports.RelevantThreadNodeRow
	for rows.Next() {
		var row messagingports.RelevantThreadNodeRow
		if scanErr := rows.Scan(&row.ThreadID, &row.RefersTo, &row.AgentID, &row.SessionID, &row.AgentType); scanErr != nil {
			continue
		}
		out = append(out, row)
	}
	return out, nil
}

func (r *MessagingRepo) FilterVisibleOpenThreads(ctx context.Context, threadIDs []int64, platformAdmin bool, userID int64) ([]int64, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT t.id
		FROM threads t
		WHERE t.id = ANY($1::bigint[])
		  AND t.state = 'open'
		  AND (
		    $2::boolean
		    OR t.owner_user_id = $3
		    OR EXISTS (
		      SELECT 1
		      FROM team_members tm
		      JOIN teams team ON team.id = tm.team_id
		      LEFT JOIN memberships mb ON mb.organization_id = team.organization_id AND mb.user_id = tm.user_id
		      WHERE tm.team_id = t.team_id
		        AND tm.user_id = $3
		        AND COALESCE(mb.role, 'member') <> 'guest'
		    )
		  )
	`, threadIDs, platformAdmin, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []int64
	for rows.Next() {
		var tid int64
		if rows.Scan(&tid) == nil {
			out = append(out, tid)
		}
	}
	return out, nil
}
