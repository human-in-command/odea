package postgres

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// CountLaterThreadLaunches counts the spawn/launch actions of one owner in a
// thread under a role, requested strictly after a moment, excluding one action.
// Emergency-switch launches count too: the requester's own relaunch is the point.
func (r *WorkerRepo) CountLaterThreadLaunches(
	ctx context.Context,
	ownerUserID, threadID int64,
	role string,
	after time.Time,
	excludeActionID int64,
) (int, error) {
	q := QuerierFromContext(ctx, r.pool)
	var n int
	err := q.QueryRow(ctx, `
		SELECT count(*)
		FROM actions a
		JOIN threads t ON t.id = a.origin_thread_id
		WHERE a.type = $6
		  AND a.origin_thread_id = $2
		  AND t.owner_user_id = $1
		  AND btrim(a.parameters->>'`+apiv3.ParamRole+`') = btrim($3)
		  AND a.requested_at > $4
		  AND a.id <> $5
		  AND a.state NOT IN ('failed', 'cancelled')
	`, ownerUserID, threadID, role, after, excludeActionID, domain.ActionTypeSessionSpawn).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count later thread launches (owner %d, thread %d): %w", ownerUserID, threadID, err)
	}
	return n, nil
}
