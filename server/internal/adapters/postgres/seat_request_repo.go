package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

var _ messagingports.SeatRequestRepository = (*MessagingRepo)(nil)

func (r *MessagingRepo) FindSeatRequestWait(ctx context.Context, statusID int64) (domain.SeatWait, bool, error) {
	var wait domain.SeatWait
	var seat string
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT COALESCE(wait.seat_key, held.seat_key, ''), COALESCE(wait.has_announced, FALSE) OR rs.eta_minutes IS NOT NULL
		FROM request_statuses rs
		JOIN sessions s ON s.id = rs.session_id
		LEFT JOIN seat_waits wait ON wait.request_status_id = rs.id
		LEFT JOIN seat_holds held ON held.lineage_id = s.lineage_id AND held.ended_at IS NULL AND held.seat_key IS NOT NULL
		JOIN crews c ON c.id = COALESCE(wait.crew_id, held.crew_id) AND c.removed_at IS NULL
		WHERE rs.id = $1
	`, statusID).Scan(&seat, &wait.HasAnnounced)
	if errors.Is(err, pgx.ErrNoRows) {
		return wait, false, nil
	}
	if err != nil {
		return wait, false, fmt.Errorf("find the seat that holds request status %d: %w", statusID, err)
	}
	wait.Seat = domain.SeatKey(seat)
	return wait, true, nil
}

func (r *MessagingRepo) RestartSeatRequest(ctx context.Context, statusID int64, now time.Time) error {
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `UPDATE request_statuses SET started_at = $2 WHERE id = $1`, statusID, now); err != nil {
		return fmt.Errorf("count the announced duration of request status %d from now: %w", statusID, err)
	}
	return nil
}

func (r *MessagingRepo) ListOpenSeatRequests(ctx context.Context, sessionID int64) ([]domain.SeatWorkRequest, error) {
	var requests []domain.SeatWorkRequest
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var request domain.SeatWorkRequest
		err := rows.Scan(&request.MessageID, &request.ThreadID)
		requests = append(requests, request)
		return err
	}, `
		SELECT DISTINCT m.id, m.thread_id
		FROM sessions s
		JOIN seat_holds held ON held.lineage_id = s.lineage_id AND held.ended_at IS NULL AND held.seat_key IS NOT NULL
		JOIN crews c ON c.id = held.crew_id AND c.removed_at IS NULL
		JOIN request_statuses rs ON rs.session_id = s.id AND rs.left_at IS NULL
		JOIN messages m ON m.id = rs.message_id AND m.kind = 'request' AND m.deleted_at IS NULL AND m.withdrawn_at IS NULL
		JOIN threads t ON t.id = m.thread_id AND t.state = 'open' AND t.archived_at IS NULL
		WHERE s.id = $1 AND `+openRequestRowSQL("m", "rs")+`
		ORDER BY m.id
	`, sessionID); err != nil {
		return nil, fmt.Errorf("list what waits for the seat of session %d: %w", sessionID, err)
	}
	return requests, nil
}

func (r *MessagingRepo) recordSeatWaitOnArrival(ctx context.Context, querier Querier, statusID, messageID, sessionID int64) error {
	if _, err := querier.Exec(ctx, `
		INSERT INTO seat_waits (crew_id, request_status_id, seat_key, asked_at)
		SELECT held.crew_id, $1, held.seat_key, m.created_at
		FROM messages m
		JOIN sessions s ON s.id = $3
		JOIN seat_holds held ON held.lineage_id = s.lineage_id AND held.ended_at IS NULL AND held.seat_key IS NOT NULL
		JOIN crews c ON c.id = held.crew_id AND c.removed_at IS NULL
		WHERE m.id = $2
		ON CONFLICT (request_status_id) WHERE request_status_id IS NOT NULL DO NOTHING
	`, statusID, messageID, sessionID); err != nil {
		return fmt.Errorf("record receiving seat for request status %d: %w", statusID, err)
	}
	return nil
}
