package postgres

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

// ListOverviewSessionWorkBuckets returns the working seconds of sessionIDs per owner
// (the owner of the session machine) and per half-hour bucket of the buckets-long grid
// that starts at windowStart. Minutes before the grid are dropped; minutes past its
// last bucket count in the last one. The caller passes the sessions of the chains it
// shows, predecessors included.
func (r *UIRepo) ListOverviewSessionWorkBuckets(ctx context.Context, sessionIDs []int64, windowStart time.Time, buckets int) ([]uiports.UIOverviewSessionWorkBucket, error) {
	if len(sessionIDs) == 0 || buckets <= 0 {
		return nil, nil
	}
	rows, err := r.q(ctx).Query(ctx, `
		WITH agg AS (
			SELECT am.session_id,
			       LEAST($3::int - 1, GREATEST(0, FLOOR(EXTRACT(EPOCH FROM (am.minute - $2::timestamptz)) / $4::double precision)::int)) AS bucket,
			       SUM(am.working_seconds)::bigint AS working_seconds,
			       (ARRAY_AGG(am.prompt_tokens_per_call ORDER BY am.minute DESC) FILTER (WHERE am.prompt_tokens_per_call IS NOT NULL))[1] AS context_tokens,
			       MAX(am.minute) FILTER (WHERE am.prompt_tokens_per_call IS NOT NULL) AS context_at
			FROM activity_minutes am
			WHERE am.session_id = ANY($1::bigint[])
			  AND am.minute >= $2::timestamptz
			GROUP BY 1, 2
		)
		SELECT agg.session_id,
		       COALESCE(m.owner_user_id, 0),
		       agg.bucket,
		       agg.working_seconds,
		       agg.context_tokens,
		       agg.context_at
		FROM agg
		JOIN sessions s ON s.id = agg.session_id
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
	`, sessionIDs, windowStart, buckets, float64(domain.OverviewWorkBucketMin*60))
	if err != nil {
		return nil, fmt.Errorf("list overview session work buckets: %w", err)
	}
	defer rows.Close()

	var out []uiports.UIOverviewSessionWorkBucket
	for rows.Next() {
		var (
			b       uiports.UIOverviewSessionWorkBucket
			seconds int64
		)
		if err := rows.Scan(&b.SessionID, &b.OwnerUserID, &b.Bucket, &seconds, &b.ContextTokens, &b.ContextAt); err != nil {
			return nil, fmt.Errorf("scan overview session work bucket: %w", err)
		}
		b.WorkingSeconds = int(seconds)
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate overview session work buckets: %w", err)
	}
	return out, nil
}

// ListOverviewLauncherNodes returns the launcher graph of sessionIDs: every session
// reached from them by relaunch predecessor or spawn parent, recursively, with its own
// relaunch predecessor and its spawn parent. Only upward links are followed, so a
// successor that never wrote is never part of the graph. The graph is not filtered by
// visibility: the caller keeps only what the viewer sees.
func (r *UIRepo) ListOverviewLauncherNodes(ctx context.Context, sessionIDs []int64) ([]uiports.UIOverviewLauncherNode, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	// One recursive term: a recursive CTE accepts a single recursive branch, so the
	// two upward links (predecessor and spawn parent) are expanded by a LATERAL VALUES
	// list instead of two UNIONed branches. The spawn parent is read by the action's key in
	// a scalar subquery: a join to actions inside the recursive term is planned as a read of
	// the whole table at every step.
	rows, err := r.q(ctx).Query(ctx, `
		WITH RECURSIVE closure AS (
			SELECT s.id, s.relaunch_of,
			       (SELECT requester_session_id FROM actions WHERE id = s.spawn_action_id) AS spawn_parent_id
			FROM sessions s
			WHERE s.id = ANY($1::bigint[])
			UNION
			SELECT p.id, p.relaunch_of,
			       (SELECT requester_session_id FROM actions WHERE id = p.spawn_action_id)
			FROM closure c
			CROSS JOIN LATERAL (VALUES (c.relaunch_of), (c.spawn_parent_id)) AS up(id)
			JOIN sessions p ON p.id = up.id
		)
		SELECT id, relaunch_of, spawn_parent_id FROM closure
	`, sessionIDs)
	if err != nil {
		return nil, fmt.Errorf("list overview launcher nodes: %w", err)
	}
	defer rows.Close()

	var out []uiports.UIOverviewLauncherNode
	for rows.Next() {
		var n uiports.UIOverviewLauncherNode
		if err := rows.Scan(&n.SessionID, &n.RelaunchOf, &n.SpawnParentID); err != nil {
			return nil, fmt.Errorf("scan overview launcher node: %w", err)
		}
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate overview launcher nodes: %w", err)
	}
	return out, nil
}
