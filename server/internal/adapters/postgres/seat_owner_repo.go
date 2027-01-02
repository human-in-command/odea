package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

func (r *OrchestrationRepo) ReadOwnerSeat(ctx context.Context, launch domain.SeatLaunch) (domain.Seat, error) {
	return readOwnerSeat(ctx, QuerierFromContext(ctx, r.pool), r.crypto, launch)
}

func checkSeatOfOwnerCrew(ctx context.Context, querier Querier, crypto contentCrypto, launch domain.SeatLaunch) error {
	_, err := readOwnerSeat(ctx, querier, crypto, launch)
	return err
}

func readOwnerSeat(ctx context.Context, querier Querier, crypto contentCrypto, launch domain.SeatLaunch) (domain.Seat, error) {
	var crewID int64
	err := querier.QueryRow(ctx, `
		SELECT c.id FROM crews c JOIN structures st ON st.id = c.structure_id
		WHERE c.id = $1 AND st.owner_user_id = $2 AND c.removed_at IS NULL
	`, launch.CrewID, launch.OwnerUserID).Scan(&crewID)
	if errors.Is(err, pgx.ErrNoRows) {
		err = domain.ErrNotFound
	}
	if err != nil {
		return domain.Seat{}, fmt.Errorf("read crew %d: %w", launch.CrewID, err)
	}
	seat, planned, err := readCrewSeat(ctx, querier, crypto, launch.OwnerUserID, launch.CrewID, launch.Seat)
	if err != nil {
		return domain.Seat{}, err
	}
	if !planned {
		return domain.Seat{}, fmt.Errorf("seat %s of crew %d: %w", launch.Seat, launch.CrewID, domain.ErrSeatNotPlanned)
	}
	return seat, nil
}

func (r *OrchestrationRepo) reserveSeatForOwner(ctx context.Context, querier Querier, launch domain.SeatLaunch, now time.Time) (*domain.LaunchedSeat, error) {
	if err := lockOwnedCrew(ctx, querier, launch.OwnerUserID, launch.CrewID); err != nil {
		return nil, err
	}
	if err := checkSeatOfOwnerCrew(ctx, querier, r.crypto, launch); err != nil {
		return nil, err
	}
	reserved := &domain.LaunchedSeat{SeatHold: domain.SeatHold{CrewID: launch.CrewID, Seat: launch.Seat, ActionID: &launch.ActionID, StartedAt: now}}
	holdID, err := insertSeatHold(ctx, querier, reserved.SeatHold)
	if err != nil {
		return nil, err
	}
	reserved.ID = holdID
	return reserved, nil
}

func (r *CrewRepo) GetSessionSeat(ctx context.Context, ownerUserID, sessionID int64) (domain.SeatKey, int64, error) {
	var seat string
	var crewID int64
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT h.seat_key, h.crew_id
		FROM sessions held
		JOIN seat_holds h ON h.lineage_id = held.lineage_id AND h.seat_key IS NOT NULL AND h.ended_at IS NULL
		JOIN crews c ON c.id = h.crew_id
		JOIN structures st ON st.id = c.structure_id
		WHERE held.id = $1 AND st.owner_user_id = $2
	`, sessionID, ownerUserID).Scan(&seat, &crewID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", 0, nil
	}
	if err != nil {
		return "", 0, fmt.Errorf("read the seat of session %d: %w", sessionID, err)
	}
	return domain.SeatKey(seat), crewID, nil
}
