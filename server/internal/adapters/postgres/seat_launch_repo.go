package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

func (r *OrchestrationRepo) ReserveLaunchedSeat(ctx context.Context, launch domain.SeatLaunch, now time.Time) (*domain.SeatHold, error) {
	var reserved *domain.SeatHold
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		querier := QuerierFromContext(txCtx, r.pool)
		hold := domain.SeatHold{ActionID: &launch.ActionID, StartedAt: now}
		var ownerUserID int64
		var launcher, launchedBy string
		err := querier.QueryRow(txCtx, `
			SELECT h.crew_id, st.owner_user_id, COALESCE(h.seat_key, ''), COALESCE(h.seat_key, h.launched_by_key)
			FROM sessions launcher
			JOIN seat_holds h ON h.lineage_id = launcher.lineage_id AND h.ended_at IS NULL
			JOIN crews c ON c.id = h.crew_id
			JOIN structures st ON st.id = c.structure_id
			WHERE launcher.id = $1
		`, launch.LauncherSessionID).Scan(&hold.CrewID, &ownerUserID, &launcher, &launchedBy)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read the seat of session %d: %w", launch.LauncherSessionID, err)
		}
		hold.LaunchedBy = domain.SeatKey(launchedBy)
		if err := lockOwnedCrew(txCtx, querier, ownerUserID, hold.CrewID); err != nil {
			return err
		}
		if launch.Seat != "" {
			seat, _, _, err := readCrewSeat(txCtx, querier, r.crypto, ownerUserID, hold.CrewID, launch.Seat)
			if err != nil {
				return err
			}
			if seat.LaunchedFrom(domain.SeatKey(launcher), launch.Level) {
				hold.Seat = seat.Key
			}
		}
		if hold.ID, err = insertSeatHold(txCtx, querier, hold); err != nil {
			return err
		}
		reserved = &hold
		return nil
	})
	return reserved, err
}

func returnUnplanned(ctx context.Context, querier Querier, former formerSeatHold, allowed bool) (string, bool, error) {
	if !allowed {
		return "", false, nil
	}
	_, err := insertSeatHold(ctx, querier, former.hold)
	if errors.Is(err, domain.ErrConflict) {
		return "", false, nil
	}
	return "", err == nil, err
}

func endUnplannedHold(ctx context.Context, querier Querier, lineageID int64, now time.Time) error {
	if _, err := querier.Exec(ctx, `
		UPDATE seat_holds SET ended_at = $2, end_reason = $3
		WHERE lineage_id = $1 AND seat_key IS NULL AND ended_at IS NULL
	`, lineageID, now, string(domain.SeatHoldMerged)); err != nil {
		return fmt.Errorf("end the unplanned place of lineage %d: %w", lineageID, err)
	}
	return nil
}
