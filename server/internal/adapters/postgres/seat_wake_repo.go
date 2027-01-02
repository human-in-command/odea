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
		err := rows.Scan(&wake.ThreadID, &wake.SessionID, &wake.OwnerUserID, &wake.MessageID)
		wakes = append(wakes, wake)
		return err
	}, `
		WITH claimed AS (
			UPDATE seat_waits SET wakes_holder = FALSE WHERE wakes_holder RETURNING crew_id, request_status_id
		)
		SELECT DISTINCT m.thread_id, COALESCE(rs.session_id, 0),
		       CASE WHEN rs.session_id IS NULL THEN st.owner_user_id ELSE 0 END,
		       CASE WHEN rs.session_id IS NULL THEN m.id ELSE 0 END
		FROM claimed
		JOIN crews c ON c.id = claimed.crew_id
		JOIN structures st ON st.id = c.structure_id
		JOIN request_statuses rs ON rs.id = claimed.request_status_id
		JOIN messages m ON m.id = rs.message_id AND m.deleted_at IS NULL AND m.withdrawn_at IS NULL
		JOIN threads t ON t.id = m.thread_id AND t.state = 'open' AND t.archived_at IS NULL
		LEFT JOIN handoffs asleep ON asleep.session_id = rs.session_id AND asleep.state = 'hibernated'
		LEFT JOIN agents human ON human.id = rs.agent_id AND human.agent_type = 'human' AND human.user_id = st.owner_user_id
		WHERE `+openRequestRowSQL("m", "rs")+`
		  AND (asleep.id IS NOT NULL OR (rs.session_id IS NULL AND human.id IS NOT NULL))
		ORDER BY m.thread_id, COALESCE(rs.session_id, 0), CASE WHEN rs.session_id IS NULL THEN m.id ELSE 0 END
	`); err != nil {
		return nil, fmt.Errorf("claim the sessions or owners that received a request: %w", err)
	}
	return wakes, nil
}
