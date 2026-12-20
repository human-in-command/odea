package postgres

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/ports"
)

// ListOwnerHandoffUsage lists the handoffs an owner requested in [since, until),
// reduced to the columns the usage screen counts.
func (r *SessionRepo) ListOwnerHandoffUsage(
	ctx context.Context,
	ownerUserID int64,
	since, until time.Time,
) ([]ports.HandoffUsageRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT trigger_kind, state, COALESCE(end_mode, ''), requested_at, done_at
		FROM handoffs
		WHERE owner_user_id = $1
		  AND requested_at >= $2
		  AND requested_at < $3
		ORDER BY requested_at, id
	`, ownerUserID, since.UTC(), until.UTC())
	if err != nil {
		return nil, fmt.Errorf("list owner handoff usage: %w", err)
	}
	defer rows.Close()
	out := make([]ports.HandoffUsageRow, 0)
	for rows.Next() {
		var row ports.HandoffUsageRow
		if err := rows.Scan(&row.TriggerKind, &row.State, &row.EndMode, &row.RequestedAt, &row.DoneAt); err != nil {
			return nil, fmt.Errorf("scan owner handoff usage: %w", err)
		}
		row.RequestedAt = row.RequestedAt.UTC()
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate owner handoff usage: %w", err)
	}
	return out, nil
}
