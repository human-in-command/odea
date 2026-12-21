package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	uiports "odea/server/internal/ports/ui"
)

var _ uiports.UIThreadContextRepository = (*UIRepo)(nil)

func (r *UIRepo) ListThreadSessionProjectRows(ctx context.Context, threadIDs []int64) ([]uiports.ThreadSessionProjectRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		WITH src AS (
		    SELECT tp.thread_id AS tid, tp.session_id AS sid, (s.ended_at IS NULL) AS is_current
		    FROM thread_participants tp
		    JOIN sessions s ON s.id = tp.session_id
		    WHERE tp.thread_id = ANY($1::bigint[]) AND tp.session_id IS NOT NULL
		    UNION ALL
		    SELECT m.thread_id AS tid, m.author_session AS sid, FALSE AS is_current
		    FROM messages m
		    WHERE m.thread_id = ANY($1::bigint[]) AND m.author_session IS NOT NULL
		    UNION ALL
		    SELECT t.id AS tid, t.created_session AS sid, FALSE AS is_current
		    FROM threads t
		    WHERE t.id = ANY($1::bigint[]) AND t.created_session IS NOT NULL
		),
		dedup AS (
		    SELECT tid, sid, bool_or(is_current) AS is_current
		    FROM src
		    GROUP BY tid, sid
		)
		SELECT dedup.tid, dedup.is_current, spa.agent_type IN ('human', 'humain'), `+sessionProjectColumnsSQL+`
		FROM dedup
		JOIN sessions s ON s.id = dedup.sid
		`+sessionProjectJoinsSQL+`
	`, threadIDs)
	if err != nil {
		return nil, fmt.Errorf("list thread session project rows: %w", err)
	}
	defer rows.Close()

	var out []uiports.ThreadSessionProjectRow
	for rows.Next() {
		var row uiports.ThreadSessionProjectRow
		in := &row.Input
		if rows.Scan(&row.ThreadID, &row.IsCurrent, &row.IsHuman,
			&in.RepositoryID, &in.Remote, &in.RepoRoot, &in.CWD,
			&in.AgentRepo, &in.MachineID, &row.MachineOwner) != nil {
			continue
		}
		out = append(out, row)
	}
	return out, nil
}

func (r *UIRepo) ListThreadsAwaitingUser(ctx context.Context, threadIDs []int64, userID int64) ([]int64, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT DISTINCT m.thread_id
		FROM messages m
		JOIN threads t ON t.id = m.thread_id
		JOIN request_statuses rs ON rs.message_id = m.id
		JOIN agents ta ON ta.id = rs.agent_id
		WHERE m.thread_id = ANY($1::bigint[])
		  AND m.kind = 'request'
		  AND m.deleted_at IS NULL
		  AND m.withdrawn_at IS NULL
		  AND t.state = 'open'
		  AND rs.done_at IS NULL
		  AND ta.agent_type IN ('human', 'humain')
		  AND (ta.user_id = $2 OR (t.owner_user_id = $2 AND ta.user_id IS NULL))
	`, threadIDs, userID)
	if err != nil {
		return nil, fmt.Errorf("list threads awaiting user: %w", err)
	}
	defer rows.Close()
	return scanInt64IDs(rows), nil
}

func (r *UIRepo) ListThreadsWithUserWakeup(ctx context.Context, threadIDs []int64, userID int64) ([]int64, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT DISTINCT w.thread_id
		FROM wakeups w
		JOIN agents a ON a.id = w.set_by_agent
		WHERE w.thread_id = ANY($1::bigint[])
		  AND w.state = 'active'
		  AND a.agent_type IN ('human', 'humain')
		  AND a.user_id = $2
	`, threadIDs, userID)
	if err != nil {
		return nil, fmt.Errorf("list threads with user wakeup: %w", err)
	}
	defer rows.Close()
	return scanInt64IDs(rows), nil
}

func (r *UIRepo) UserSpaceExists(ctx context.Context, userID int64, key string) (bool, error) {
	var exists bool
	if err := r.q(ctx).QueryRow(ctx, `
			SELECT EXISTS(SELECT 1 FROM spaces WHERE owner_user_id = $1 AND key = $2)
		`, userID, key).Scan(&exists); err != nil {
		return false, err
	}
	return exists, nil
}

func (r *UIRepo) ListOverviewSessionProjectRows(ctx context.Context, sessionIDs []int64) ([]uiports.SessionProjectRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT s.id, `+sessionProjectColumnsSQL+`
		FROM sessions s
		`+sessionProjectJoinsSQL+`
		WHERE s.id = ANY($1::bigint[])
	`, sessionIDs)
	if err != nil {
		return nil, fmt.Errorf("list overview session project rows: %w", err)
	}
	defer rows.Close()

	var out []uiports.SessionProjectRow
	for rows.Next() {
		var row uiports.SessionProjectRow
		in := &row.Input
		if rows.Scan(&row.SessionID, &in.RepositoryID, &in.Remote, &in.RepoRoot, &in.CWD,
			&in.AgentRepo, &in.MachineID, &row.MachineOwner) != nil {
			continue
		}
		out = append(out, row)
	}
	return out, nil
}

func scanInt64IDs(rows pgx.Rows) []int64 {
	var ids []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	return ids
}
