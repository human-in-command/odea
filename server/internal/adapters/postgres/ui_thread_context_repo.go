package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	uiports "odea/server/internal/ports/ui"
	"odea/server/internal/reqcache"
	"odea/shared/apiv3"
)

var _ uiports.UIThreadContextRepository = (*UIRepo)(nil)

// ThreadSessionProjectRowsSQL returns each thread's relevant sessions with project fields.
// Threads with an active non-human participant never use historical rows in
// domain.DeriveThreadContext, so only the rest scan messages via ix_messages_thread_authors (000085).
const ThreadSessionProjectRowsSQL = `
		WITH tp_rows AS MATERIALIZED (
		    SELECT tp.thread_id AS tid, tp.session_id AS sid,
		           (s.ended_at IS NULL) AS is_current,
		           (s.ended_at IS NULL AND a.agent_type <> 'human') AS is_current_agent
		    FROM thread_participants tp
		    JOIN sessions s ON s.id = tp.session_id
		    JOIN agents a ON a.id = s.agent_id
		    WHERE tp.thread_id = ANY($1::bigint[]) AND tp.session_id IS NOT NULL
		),
		need_hist AS MATERIALIZED (
		    SELECT u.tid
		    FROM unnest($1::bigint[]) AS u(tid)
		    WHERE NOT EXISTS (
		        SELECT 1 FROM tp_rows c WHERE c.tid = u.tid AND c.is_current_agent
		    )
		),
		src AS (
		    SELECT tid, sid, is_current FROM tp_rows
		    UNION ALL
		    SELECT m.thread_id AS tid, m.author_session AS sid, FALSE AS is_current
		    FROM messages m
		    WHERE m.thread_id IN (SELECT tid FROM need_hist) AND m.author_session IS NOT NULL
		    UNION ALL
		    SELECT t.id AS tid, t.created_session AS sid, FALSE AS is_current
		    FROM threads t
		    WHERE t.id IN (SELECT tid FROM need_hist) AND t.created_session IS NOT NULL
		),
		dedup AS (
		    SELECT tid, sid, bool_or(is_current) AS is_current
		    FROM src
		    GROUP BY tid, sid
		)
		SELECT dedup.tid, dedup.is_current, spa.agent_type = 'human', ` + sessionProjectColumnsSQL + `
		FROM dedup
		JOIN sessions s ON s.id = dedup.sid
		` + sessionProjectJoinsSQL + `
	`

func (r *UIRepo) ListThreadSessionProjectRows(ctx context.Context, threadIDs []int64) ([]uiports.ThreadSessionProjectRow, error) {
	rows, err := r.q(ctx).Query(ctx, ThreadSessionProjectRowsSQL, threadIDs)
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
		  AND ta.agent_type = 'human'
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
		  AND a.agent_type = 'human'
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

// ListOverviewSessionExtras reads, in one query, what the overview needs of sessions beyond
// their row: project fields, machine owner and the launch level keys of the spawn action
// parameters (#1435). The rest of the parameters, the launch brief included, is left in the
// database: it is large and nothing here reads it. Within a request that carries
// reqcache.WithSessionExtras, a session already read is not read again.
func (r *UIRepo) ListOverviewSessionExtras(ctx context.Context, sessionIDs []int64) ([]uiports.OverviewSessionExtraRow, error) {
	cache := reqcache.SessionExtrasFrom(ctx)
	var out []uiports.OverviewSessionExtraRow
	missing := sessionIDs
	if cache != nil {
		missing = make([]int64, 0, len(sessionIDs))
		for _, id := range sessionIDs {
			x, ok := cache.Get(id)
			if !ok {
				missing = append(missing, id)
			} else if x.Found {
				out = append(out, uiports.OverviewSessionExtraRow{SessionID: id, Input: x.Input, MachineOwner: x.MachineOwner, Parameters: x.Parameters})
			}
		}
	}
	if len(missing) == 0 {
		return out, nil
	}
	rows, err := r.q(ctx).Query(ctx, `
		WITH superseded AS MATERIALIZED (
		    SELECT DISTINCT relaunch_of AS id
		    FROM sessions
		    WHERE id = ANY($1::bigint[]) AND relaunch_of IS NOT NULL AND id > relaunch_of
		)
		SELECT s.id,
		       CASE
		           WHEN s.spawn_action_id IS NOT NULL AND sup.id IS NULL
		           THEN (SELECT jsonb_build_object('level', p->'`+apiv3.ParamLevel+`', 'rank', p->'`+apiv3.ParamRank+`') FROM (SELECT act.parameters AS p FROM actions act WHERE act.id = s.spawn_action_id) x)
		       END,
		       `+sessionProjectColumnsSQL+`
		FROM sessions s
		`+sessionProjectJoinsSQL+`
		LEFT JOIN superseded sup ON sup.id = s.id
		WHERE s.id = ANY($1::bigint[])
	`, missing)
	if err != nil {
		return nil, fmt.Errorf("list overview session extras: %w", err)
	}
	defer rows.Close()

	found := make(map[int64]struct{}, len(missing))
	for rows.Next() {
		var row uiports.OverviewSessionExtraRow
		in := &row.Input
		if rows.Scan(&row.SessionID, &row.Parameters, &in.RepositoryID, &in.Remote, &in.RepoRoot, &in.CWD,
			&in.AgentRepo, &in.MachineID, &row.MachineOwner) != nil {
			continue
		}
		found[row.SessionID] = struct{}{}
		out = append(out, row)
		if cache != nil {
			cache.Put(row.SessionID, reqcache.SessionExtra{Input: row.Input, MachineOwner: row.MachineOwner, Parameters: row.Parameters, Found: true})
		}
	}
	if cache != nil {
		for _, id := range missing {
			if _, ok := found[id]; !ok {
				cache.Put(id, reqcache.SessionExtra{})
			}
		}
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
