package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

type launcherSeat struct {
	crewID      int64
	ownerUserID int64
	seat        domain.SeatKey
	countedFor  domain.SeatKey
}

func (r *OrchestrationRepo) CheckLaunchedSeat(ctx context.Context, launch domain.SeatLaunch) error {
	querier := QuerierFromContext(ctx, r.pool)
	launcher, seated, err := seatOfLauncher(ctx, querier, launch.LauncherSessionID)
	if err != nil || !seated {
		return err
	}
	_, err = seatLaunchedInto(ctx, querier, r.crypto, launcher, launch)
	return err
}

func (r *OrchestrationRepo) ReserveLaunchedSeat(ctx context.Context, launch domain.SeatLaunch, now time.Time) (*domain.SeatHold, error) {
	var reserved *domain.SeatHold
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		querier := QuerierFromContext(txCtx, r.pool)
		launcher, seated, err := seatOfLauncher(txCtx, querier, launch.LauncherSessionID)
		if err != nil || !seated {
			return err
		}
		if err := lockOwnedCrew(txCtx, querier, launcher.ownerUserID, launcher.crewID); err != nil {
			return err
		}
		hold := domain.SeatHold{CrewID: launcher.crewID, LaunchedBy: launcher.countedFor, ActionID: &launch.ActionID, StartedAt: now}
		if hold.Seat, err = seatLaunchedInto(txCtx, querier, r.crypto, launcher, launch); err != nil {
			return err
		}
		if hold.ID, err = insertSeatHold(txCtx, querier, hold); err != nil {
			return err
		}
		reserved = &hold
		return nil
	})
	return reserved, err
}

func seatOfLauncher(ctx context.Context, querier Querier, sessionID int64) (launcherSeat, bool, error) {
	var launcher launcherSeat
	var seat, countedFor string
	err := querier.QueryRow(ctx, `
		SELECT h.crew_id, st.owner_user_id, COALESCE(h.seat_key, ''), COALESCE(h.seat_key, h.launched_by_key)
		FROM sessions launcher
		JOIN seat_holds h ON h.lineage_id = launcher.lineage_id AND h.ended_at IS NULL
		JOIN crews c ON c.id = h.crew_id
		JOIN structures st ON st.id = c.structure_id
		WHERE launcher.id = $1
	`, sessionID).Scan(&launcher.crewID, &launcher.ownerUserID, &seat, &countedFor)
	if errors.Is(err, pgx.ErrNoRows) {
		return launcherSeat{}, false, nil
	}
	if err != nil {
		return launcherSeat{}, false, fmt.Errorf("read the seat of session %d: %w", sessionID, err)
	}
	launcher.seat, launcher.countedFor = domain.SeatKey(seat), domain.SeatKey(countedFor)
	return launcher, true, nil
}

func seatLaunchedInto(ctx context.Context, querier Querier, crypto contentCrypto, launcher launcherSeat, launch domain.SeatLaunch) (domain.SeatKey, error) {
	if launch.Seat == "" {
		return "", nil
	}
	seat, _, _, err := readCrewSeat(ctx, querier, crypto, launcher.ownerUserID, launcher.crewID, launch.Seat)
	if err != nil {
		return "", err
	}
	taken, err := seat.TakesLaunch(launcher.seat, launch.Level)
	if err != nil {
		return "", fmt.Errorf("seat %s of crew %d: %w", launch.Seat, launcher.crewID, err)
	}
	if !taken {
		return "", nil
	}
	return seat.Key, nil
}

func reserveForLateRelief(ctx context.Context, querier Querier, actionID int64, now time.Time) error {
	if _, err := querier.Exec(ctx, `
		INSERT INTO seat_holds (crew_id, seat_key, launched_by_key, action_id, started_at, ended_at, end_reason)
		SELECT former.crew_id, former.seat_key, former.launched_by_key, $1::bigint, $2::timestamptz, $2::timestamptz, $3::text
		FROM handoffs ho
		JOIN sessions pred ON pred.id = ho.session_id
		CROSS JOIN LATERAL (
			SELECT h.crew_id, h.seat_key, h.launched_by_key, h.ended_at, h.end_reason
			FROM seat_holds h
			WHERE h.lineage_id = pred.lineage_id
			ORDER BY h.ended_at IS NULL DESC, h.ended_at DESC, h.id DESC
			LIMIT 1
		) former
		WHERE ho.action_id = $1 AND ho.state = 'abandoned' AND former.ended_at IS NOT NULL AND former.end_reason = ANY($4::text[])
		ORDER BY ho.id DESC
		LIMIT 1
	`, actionID, now, string(domain.SeatHoldLaunchFailed), seatHoldEndsGivingBack()); err != nil {
		return fmt.Errorf("find the place left for the relief of launch %d: %w", actionID, err)
	}
	return nil
}

func seatHoldEndsGivingBack() []string {
	ends := []string{}
	for _, end := range domain.SeatHoldEndsGivingBack() {
		ends = append(ends, string(end))
	}
	return ends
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
