package postgres

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

// ListOverviewSessionWorkBuckets returns the working seconds of sessionIDs per
// half-hour bucket of the buckets-long grid that starts at windowStart. Minutes
// before the grid are dropped; minutes past its last bucket count in the last one.
// The caller passes the sessions of the chains it shows, predecessors included.
func (r *UIRepo) ListOverviewSessionWorkBuckets(ctx context.Context, sessionIDs []int64, windowStart time.Time, buckets int) ([]uiports.UIOverviewSessionWorkBucket, error) {
	if len(sessionIDs) == 0 || buckets <= 0 {
		return nil, nil
	}
	rows, err := r.q(ctx).Query(ctx, `
		SELECT am.session_id,
		       LEAST($3::int - 1, GREATEST(0, FLOOR(EXTRACT(EPOCH FROM (am.minute - $2::timestamptz)) / $4::double precision)::int)) AS bucket,
		       SUM(am.working_seconds)::bigint
		FROM activity_minutes am
		WHERE am.session_id = ANY($1::bigint[])
		  AND am.minute >= $2::timestamptz
		GROUP BY 1, 2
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
		if err := rows.Scan(&b.SessionID, &b.Bucket, &seconds); err != nil {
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
// reached from them by relaunch predecessor or spawn parent, recursively, with its
// own relaunch predecessor, its spawn parent, and the current head of its chain (the
// latest session reached by following relaunches forward). The graph is not
// filtered by visibility: the caller keeps only what the viewer sees.
func (r *UIRepo) ListOverviewLauncherNodes(ctx context.Context, sessionIDs []int64) ([]uiports.UIOverviewLauncherNode, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	rows, err := r.q(ctx).Query(ctx, `
		WITH RECURSIVE closure AS (
			SELECT s.id, s.relaunch_of, sa.requester_session_id AS spawn_parent_id
			FROM sessions s
			LEFT JOIN actions sa ON sa.id = s.spawn_action_id
			WHERE s.id = ANY($1::bigint[])
			UNION
			SELECT p.id, p.relaunch_of, pa.requester_session_id
			FROM closure c
			JOIN sessions p ON p.id = c.relaunch_of OR p.id = c.spawn_parent_id
			LEFT JOIN actions pa ON pa.id = p.spawn_action_id
		),
		fwd AS (
			SELECT id AS origin, id AS member FROM closure
			UNION
			SELECT f.origin, s.id
			FROM fwd f
			JOIN sessions s ON s.relaunch_of = f.member
		),
		heads AS (
			SELECT origin, MAX(member) AS head_id FROM fwd GROUP BY origin
		)
		SELECT c.id, c.relaunch_of, c.spawn_parent_id, h.head_id
		FROM closure c
		JOIN heads h ON h.origin = c.id
	`, sessionIDs)
	if err != nil {
		return nil, fmt.Errorf("list overview launcher nodes: %w", err)
	}
	defer rows.Close()

	var out []uiports.UIOverviewLauncherNode
	for rows.Next() {
		var n uiports.UIOverviewLauncherNode
		if err := rows.Scan(&n.SessionID, &n.RelaunchOf, &n.SpawnParentID, &n.ChainHeadID); err != nil {
			return nil, fmt.Errorf("scan overview launcher node: %w", err)
		}
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate overview launcher nodes: %w", err)
	}
	return out, nil
}
