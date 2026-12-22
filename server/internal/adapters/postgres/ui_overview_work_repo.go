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
// The caller passes only sessions it already read as visible.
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
