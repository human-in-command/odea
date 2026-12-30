package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

var _ messagingports.ThreadActivityRepository = (*MessagingRepo)(nil)

const threadActivitySQL = `
	WITH RECURSIVE open_sessions AS MATERIALIZED (
		SELECT s.id, s.agent_id, s.code, COALESCE(s.role, '') AS role, a.name,
		       COALESCE(NULLIF(a.repo, ''), 'aucun') AS repo, s.relaunch_of
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		WHERE s.ended_at IS NULL
		  AND a.agent_type <> 'human'
		  AND ($1::bigint <= 0 OR COALESCE(a.user_id, m.owner_user_id, 0) = $1)
	), edges AS MATERIALIZED (
		SELECT requester_session_id, target_session_id, result_session_id, origin_thread_id
		FROM actions
		WHERE type = $2
		  AND state IN ('requested', 'in_progress', 'done')
		  AND (
		    target_session_id = ANY(ARRAY(SELECT id FROM open_sessions))
		    OR requester_session_id = ANY(ARRAY(SELECT id FROM open_sessions))
		    OR result_session_id = ANY(ARRAY(SELECT id FROM open_sessions))
		  )
	), relevant_threads AS (
		SELECT t.id, t.refers_to
		FROM threads t
		WHERE t.state = 'open'
		  AND EXISTS (SELECT 1 FROM open_sessions)
		  AND (
		    t.id = ANY($3::bigint[])
		    OR t.id IN (
		        SELECT e.origin_thread_id FROM edges e
		        WHERE COALESCE(e.result_session_id, e.target_session_id) IS NOT NULL
		          AND e.origin_thread_id IS NOT NULL
		    )
		    OR EXISTS (
		        SELECT 1 FROM thread_participants tp
		        WHERE tp.thread_id = t.id
		          AND (
		            tp.session_id = ANY(ARRAY(SELECT id FROM open_sessions))
		            OR (tp.session_id IS NULL AND tp.agent_id = ANY(ARRAY(SELECT agent_id FROM open_sessions)))
		          )
		    )
		  )
		UNION
		SELECT p.id, p.refers_to
		FROM threads p
		JOIN relevant_threads rt ON rt.refers_to = p.id
		WHERE p.state = 'open'
	)
	SELECT 'session'::text AS section, id AS n1, agent_id AS n2, relaunch_of AS n3, NULL::bigint AS n4,
	       code AS t1, role AS t2, name AS t3, repo AS t4
	FROM open_sessions
	UNION ALL
	SELECT 'edge', requester_session_id, target_session_id, result_session_id, origin_thread_id,
	       NULL::text, NULL::text, NULL::text, NULL::text
	FROM edges
	UNION ALL
	SELECT 'node', rt.id, rt.refers_to, tp.agent_id, tp.session_id,
	       a.agent_type, NULL::text, NULL::text, NULL::text
	FROM relevant_threads rt
	LEFT JOIN thread_participants tp ON tp.thread_id = rt.id
	LEFT JOIN agents a ON a.id = tp.agent_id`

func (r *MessagingRepo) LoadThreadActivity(ctx context.Context, viewerUserID int64, threadIDs []int64) (messagingports.ThreadActivity, error) {
	var out messagingports.ThreadActivity
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, threadActivitySQL, viewerUserID, domain.ActionTypeSessionSpawn, threadIDs)
	if err != nil {
		return out, fmt.Errorf("load thread activity: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		if err := appendThreadActivityRow(rows, &out); err != nil {
			return messagingports.ThreadActivity{}, fmt.Errorf("scan thread activity: %w", err)
		}
	}
	if err := rows.Err(); err != nil {
		return messagingports.ThreadActivity{}, fmt.Errorf("iterate thread activity: %w", err)
	}
	return out, nil
}

func appendThreadActivityRow(rows pgx.Rows, out *messagingports.ThreadActivity) error {
	var (
		section        string
		n1, n2, n3, n4 *int64
		t1, t2, t3, t4 *string
	)
	if err := rows.Scan(&section, &n1, &n2, &n3, &n4, &t1, &t2, &t3, &t4); err != nil {
		return err
	}
	switch section {
	case "session":
		out.Sessions = append(out.Sessions, messagingports.OpenActivitySessionRow{
			ID: derefInt64(n1), AgentID: derefInt64(n2), RelaunchOf: n3,
			Code: derefText(t1), Role: derefText(t2), AgentName: derefText(t3), Repo: derefText(t4),
		})
	case "edge":
		out.Edges = append(out.Edges, messagingports.SpawnActionEdgeRow{
			RequesterSessionID: n1, TargetSessionID: n2, ResultSessionID: n3, OriginThreadID: n4,
		})
	case "node":
		out.Nodes = append(out.Nodes, messagingports.RelevantThreadNodeRow{
			ThreadID: derefInt64(n1), RefersTo: n2, AgentID: n3, SessionID: n4, AgentType: t1,
		})
	}
	return nil
}

func (r *MessagingRepo) FilterVisibleOpenThreads(ctx context.Context, threadIDs []int64, userID int64) ([]int64, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT t.id
		FROM threads t
		WHERE t.id = ANY($1::bigint[])
		  AND t.state = 'open'
		  AND `+uiUserSeesThreadSQLParam("$2")+`
	`, threadIDs, userID)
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
