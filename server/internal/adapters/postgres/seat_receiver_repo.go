package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

func (r *StructureObservationRepo) ReadSeatReceiverHolds(ctx context.Context, crewID int64) ([]domain.SeatReceiverHold, error) {
	var holds []domain.SeatReceiverHold
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var hold domain.SeatReceiverHold
		var seat string
		if err := rows.Scan(&seat, &hold.Candidate.Lineage, &hold.Candidate.StartedAt, &hold.Candidate.OpenRequests); err != nil {
			return err
		}
		hold.Seat = domain.SeatKey(seat)
		holds = append(holds, hold)
		return nil
	}, `
		SELECT h.seat_key, h.lineage_id,
		       COALESCE((SELECT min(origin.started_at) FROM sessions origin WHERE origin.lineage_id = h.lineage_id), relay.started_at),
		       (SELECT count(*)::int
		        FROM request_statuses rs
		        JOIN messages m ON m.id = rs.message_id
		        JOIN threads t ON t.id = m.thread_id
		        WHERE rs.session_id = relay.id
		          AND t.state = 'open' AND t.archived_at IS NULL
		          AND `+openRequestRowSQL("m", "rs")+`)
		FROM seat_holds h
		JOIN session_lineages l ON l.id = h.lineage_id
		JOIN sessions relay ON relay.id = l.current_session_id
		WHERE h.crew_id = $1 AND h.ended_at IS NULL AND relay.ended_at IS NULL
		ORDER BY h.id
	`, crewID); err != nil {
		return nil, fmt.Errorf("read the holders of the seats of crew %d: %w", crewID, err)
	}
	return holds, nil
}
