package postgres

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	launchports "odea/server/internal/ports/launch"
)

var _ launchports.SeatReleaseRepository = (*OrchestrationRepo)(nil)

func (r *OrchestrationRepo) ReleaseFailedLaunchSeat(ctx context.Context, actionID int64, now time.Time) (int64, error) {
	var ownerUserID int64
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		UPDATE seat_holds h
		SET ended_at = $2, end_reason = $3
		FROM crews c
		JOIN structures st ON st.id = c.structure_id
		WHERE h.action_id = $1 AND h.lineage_id IS NULL AND h.ended_at IS NULL
		  AND c.id = h.crew_id
		RETURNING st.owner_user_id
	`, actionID, now, string(domain.SeatHoldLaunchFailed)).Scan(&ownerUserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("release unclaimed seat hold for failed launch %d: %w", actionID, err)
	}
	return ownerUserID, nil
}

func freeEndedSeats(ctx context.Context, crews *CrewRepo, now time.Time, sessionIDs ...int64) error {
	return freeSeatsOfEnded(ctx, crews, now, sessionIDs, false)
}

func freeSeatsOfEnded(ctx context.Context, crews *CrewRepo, now time.Time, sessionIDs []int64, asleepToo bool) error {
	querier := QuerierFromContext(ctx, crews.pool)
	ends, leaving := map[int64]domain.SeatHoldEnd{}, map[int64][]int64{}
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var holdID, crewID, lineageID int64
		var reason string
		var abandoned, asleep bool
		if err := rows.Scan(&holdID, &crewID, &lineageID, &reason, &abandoned, &asleep); err != nil {
			return err
		}
		leaving[crewID] = append(leaving[crewID], lineageID)
		ends[holdID] = domain.SeatHoldEndOfSession(domain.SessionEndReason(reason), abandoned)
		if asleep {
			ends[holdID] = domain.SeatHoldMachineRevoked
		}
		return nil
	}, `
		SELECT h.id, h.crew_id, h.lineage_id, held.end_reason,
		       EXISTS (SELECT 1 FROM handoffs gone
		               WHERE gone.session_id = held.id AND gone.state = 'abandoned' AND gone.abandoned_at > held.ended_at
		                 AND COALESCE(gone.abandon_cause, '') <> ALL($2::text[])),
		       EXISTS (SELECT 1 FROM handoffs asleep WHERE asleep.session_id = held.id AND asleep.state = 'hibernated')
		FROM seat_holds h
		JOIN session_lineages l ON l.id = h.lineage_id
		JOIN sessions held ON held.id = l.current_session_id
		WHERE h.ended_at IS NULL AND held.ended_at IS NOT NULL AND held.id = ANY($1::bigint[])
		  AND NOT EXISTS (SELECT 1 FROM handoffs next
		                  WHERE next.session_id = held.id
		                    AND (next.state IN ('handoff_note', 'launch') OR (next.state = 'hibernated' AND NOT $3::boolean)))
		ORDER BY h.id
		FOR NO KEY UPDATE OF h
	`, sessionIDs, []string{string(domain.HandoffAbandonSessionEnded), string(domain.HandoffAbandonSleepCancelled)}, asleepToo); err != nil {
		return fmt.Errorf("find the places left by sessions %v: %w", sessionIDs, err)
	}
	for _, crewID := range slices.Sorted(maps.Keys(leaving)) {
		leave := domain.SeatLeave{CrewID: crewID, Lineages: leaving[crewID], Cause: domain.RequestMoveSessionEnded}
		if err := NewTxManager(crews.pool).WithinTx(ctx, func(txCtx context.Context) error {
			_, err := crews.PassOnRequests(txCtx, leave, now)
			return err
		}); err != nil {
			slog.ErrorContext(ctx, "the seats are freed without passing on their requests",
				slog.Int64("crew_id", crewID), slog.Any("session_ids", sessionIDs), slog.String("error", err.Error()))
		}
	}
	for holdID, end := range ends {
		if _, err := querier.Exec(ctx, `
			UPDATE seat_holds SET ended_at = $2, end_reason = $3 WHERE id = $1 AND ended_at IS NULL
		`, holdID, now, string(end)); err != nil {
			return fmt.Errorf("free seat hold %d: %w", holdID, err)
		}
	}
	return nil
}

func freeEndedSeatsOfMachine(ctx context.Context, crews *CrewRepo, machineID int64, now time.Time) error {
	sessionIDs, err := seatedEndedSessions(ctx, QuerierFromContext(ctx, crews.pool), `a.machine_id = $1`, machineID)
	if err != nil {
		return fmt.Errorf("machine %d: %w", machineID, err)
	}
	return freeSeatsOfEnded(ctx, crews, now, sessionIDs, true)
}

func seatedEndedSessions(ctx context.Context, querier Querier, conditionSQL string, args ...any) ([]int64, error) {
	var sessionIDs []int64
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var sessionID int64
		if err := rows.Scan(&sessionID); err != nil {
			return err
		}
		sessionIDs = append(sessionIDs, sessionID)
		return nil
	}, `
		SELECT held.id
		FROM seat_holds h
		JOIN session_lineages l ON l.id = h.lineage_id
		JOIN sessions held ON held.id = l.current_session_id
		JOIN agents a ON a.id = held.agent_id
		WHERE h.ended_at IS NULL AND held.ended_at IS NOT NULL AND `+conditionSQL+`
	`, args...); err != nil {
		return nil, fmt.Errorf("find the ended sessions that hold a seat: %w", err)
	}
	return sessionIDs, nil
}

func (r *WorkerRepo) FreeUnclaimedSeats(ctx context.Context, finishedBefore, now time.Time) (int, error) {
	querier := QuerierFromContext(ctx, r.pool)
	tag, err := querier.Exec(ctx, `
		UPDATE seat_holds h
		SET ended_at = $2, end_reason = $3
		FROM actions act
		WHERE act.id = h.action_id AND h.lineage_id IS NULL AND h.ended_at IS NULL
		  AND act.state NOT IN ('requested', 'in_progress') AND act.finished_at < $1
	`, finishedBefore, now, string(domain.SeatHoldLaunchFailed))
	if err != nil {
		return 0, fmt.Errorf("free the places of launches that brought no session: %w", err)
	}
	forgotten, err := seatedEndedSessions(ctx, querier, `NOT EXISTS (SELECT 1 FROM handoffs next
		WHERE next.session_id = held.id AND next.state IN ('handoff_note', 'launch', 'hibernated'))`)
	if err != nil {
		return 0, err
	}
	if len(forgotten) > 0 {
		if err := freeEndedSeats(ctx, &CrewRepo{pool: r.pool, crypto: r.crypto}, now, forgotten...); err != nil {
			return 0, err
		}
	}
	return int(tag.RowsAffected()) + len(forgotten), nil
}
