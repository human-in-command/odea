package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	structuresports "odea/server/internal/ports/structures"
)

var _ structuresports.SeatWakeRepository = (*CrewRepo)(nil)

func (r *CrewRepo) ClaimSeatWakes(ctx context.Context) ([]domain.SeatWake, error) {
	var wakes []domain.SeatWake
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var wake domain.SeatWake
		err := rows.Scan(&wake.ThreadID, &wake.SessionID)
		wakes = append(wakes, wake)
		return err
	}, `
		WITH claimed AS (
			UPDATE seat_waits SET wakes_holder = FALSE WHERE wakes_holder RETURNING request_status_id
		)
		SELECT DISTINCT m.thread_id, rs.session_id
		FROM claimed
		JOIN request_statuses rs ON rs.id = claimed.request_status_id
		JOIN messages m ON m.id = rs.message_id AND m.deleted_at IS NULL AND m.withdrawn_at IS NULL
		JOIN handoffs asleep ON asleep.session_id = rs.session_id AND asleep.state = 'hibernated'
		WHERE `+openRequestRowSQL("m", "rs")+`
		ORDER BY m.thread_id, rs.session_id
	`); err != nil {
		return nil, fmt.Errorf("claim the sleeping sessions that received a request: %w", err)
	}
	return wakes, nil
}
