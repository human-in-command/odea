package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

func (r *CrewRepo) LockOpenSeatHolds(ctx context.Context, ownerUserID, crewID int64) (map[domain.SeatKey]int, error) {
	querier, locking := TxFromContext(ctx)
	if !locking {
		return nil, fmt.Errorf("count the seat holds of crew %d: the lock needs a transaction", crewID)
	}
	if err := lockOwnedCrew(ctx, querier, ownerUserID, crewID); err != nil {
		return nil, err
	}
	counts := map[domain.SeatKey]int{}
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var seat string
		var count int
		if err := rows.Scan(&seat, &count); err != nil {
			return err
		}
		counts[domain.SeatKey(seat)] = count
		return nil
	}, `
		SELECT seat_key, count(*) FROM seat_holds WHERE crew_id = $1 AND seat_key IS NOT NULL AND ended_at IS NULL GROUP BY seat_key
	`, crewID); err != nil {
		return nil, fmt.Errorf("count the seat holds of crew %d: %w", crewID, err)
	}
	return counts, nil
}

func (r *CrewRepo) ReserveSeat(ctx context.Context, ownerUserID, crewID int64, seat domain.SeatKey, actionID int64, placement domain.SeatPlacement, now time.Time) (int64, error) {
	var holdID int64
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		querier := QuerierFromContext(txCtx, r.pool)
		if err := r.openSeat(txCtx, querier, ownerUserID, crewID, seat, placement); err != nil {
			return err
		}
		var launching int64
		err := querier.QueryRow(txCtx, `
			SELECT act.id FROM actions act
			WHERE act.id = $1 AND act.state IN ('requested', 'in_progress') AND `+actionOwnerUserIDSQL("act")+` = $2
			FOR SHARE OF act
		`, actionID, ownerUserID).Scan(&launching)
		if errors.Is(err, pgx.ErrNoRows) {
			err = domain.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("read the launch %d: %w", actionID, err)
		}
		holdID, err = insertSeatHold(txCtx, querier, domain.SeatHold{CrewID: crewID, Seat: seat, ActionID: &actionID, StartedAt: now})
		return err
	})
	return holdID, err
}

func (r *CrewRepo) HoldSeat(ctx context.Context, ownerUserID, crewID int64, seat domain.SeatKey, sessionID int64, placement domain.SeatPlacement, now time.Time) (int64, error) {
	var holdID int64
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		querier := QuerierFromContext(txCtx, r.pool)
		if err := r.openSeat(txCtx, querier, ownerUserID, crewID, seat, placement); err != nil {
			return err
		}
		lineageID, err := lockSeatHolderLineage(txCtx, querier, ownerUserID, sessionID)
		if err != nil {
			return err
		}
		if err := endUnplannedHold(txCtx, querier, lineageID, now); err != nil {
			return err
		}
		holdID, err = insertSeatHold(txCtx, querier, domain.SeatHold{CrewID: crewID, Seat: seat, LineageID: &lineageID, StartedAt: now})
		if err != nil {
			return err
		}
		return takeSeat(txCtx, querier, r.crypto, sessionID, now)
	})
	return holdID, err
}

func (r *CrewRepo) openSeat(ctx context.Context, querier Querier, ownerUserID, crewID int64, key domain.SeatKey, placement domain.SeatPlacement) error {
	if err := lockOwnedCrew(ctx, querier, ownerUserID, crewID); err != nil {
		return err
	}
	observations := StructureObservationRepo{pool: r.pool, crypto: r.crypto, levels: NewOrchestrationRepo(r.pool)}
	work, isWorking, err := observations.ReadCrewWork(ctx, crewID, domain.AskedGesture{})
	if err != nil {
		return err
	}
	if !isWorking {
		return fmt.Errorf("seat %s of crew %d: %w", key, crewID, domain.ErrSeatNotPlanned)
	}
	if err := work.JudgePlacement(key, placement); err != nil {
		return fmt.Errorf("seat %s of crew %d: %w", key, crewID, err)
	}
	return nil
}

func lockSeatHolderLineage(ctx context.Context, querier Querier, ownerUserID, sessionID int64) (int64, error) {
	var lineageID *int64
	var current, liaison bool
	err := querier.QueryRow(ctx, `
		SELECT held.lineage_id,
		       NOT EXISTS (SELECT 1 FROM session_lineages l WHERE l.id = held.lineage_id AND l.current_session_id <> held.id),
		       `+liaisonSessionSQL("held.id")+`
		FROM sessions held
		WHERE held.id = $1 AND held.ended_at IS NULL AND `+sessionOwnerUserIDSQL("$1")+` = $2
		FOR NO KEY UPDATE OF held
	`, sessionID, ownerUserID).Scan(&lineageID, &current, &liaison)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !current) {
		err = domain.ErrNotFound
	}
	if err == nil && liaison {
		err = domain.ErrSeatForLiaison
	}
	if err != nil {
		return 0, fmt.Errorf("read the lineage of session %d: %w", sessionID, err)
	}
	if lineageID == nil {
		return startSessionLineage(ctx, querier, sessionID)
	}
	return *lineageID, nil
}

func insertSeatHold(ctx context.Context, querier Querier, hold domain.SeatHold) (int64, error) {
	var holdID int64
	err := querier.QueryRow(ctx, `
		INSERT INTO seat_holds (crew_id, seat_key, lineage_id, action_id, started_at, counts_for_key)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT DO NOTHING
		RETURNING id
	`, hold.CrewID, nonEmptyStringPtr(string(hold.Seat)), hold.LineageID, hold.ActionID, hold.StartedAt, nonEmptyStringPtr(string(hold.CountsFor))).Scan(&holdID)
	if errors.Is(err, pgx.ErrNoRows) {
		err = domain.ErrConflict
	}
	if err != nil {
		return 0, fmt.Errorf("hold seat %s of crew %d: %w", hold.Seat, hold.CrewID, err)
	}
	return holdID, nil
}

func mergeSeatHolds(ctx context.Context, querier Querier, from, into int64) error {
	if _, err := querier.Exec(ctx, `
		UPDATE seat_holds yielding SET ended_at = now(), end_reason = $3
		FROM seat_holds kept
		WHERE yielding.lineage_id IN ($1, $2) AND yielding.ended_at IS NULL
		  AND kept.lineage_id IN ($1, $2) AND kept.ended_at IS NULL AND kept.lineage_id <> yielding.lineage_id
		  AND CASE WHEN (yielding.seat_key IS NULL) = (kept.seat_key IS NULL)
		           THEN yielding.lineage_id = $1
		           ELSE yielding.seat_key IS NULL END
	`, from, into, string(domain.SeatHoldMerged)); err != nil {
		return fmt.Errorf("end one of the places of lineages %d and %d: %w", from, into, err)
	}
	if _, err := querier.Exec(ctx, `UPDATE seat_holds SET lineage_id = $2 WHERE lineage_id = $1`, from, into); err != nil {
		return fmt.Errorf("move the places of lineage %d to lineage %d: %w", from, into, err)
	}
	return nil
}

func (r *CrewRepo) EndSeatHold(ctx context.Context, ownerUserID, holdID int64, end domain.SeatHoldEnd, now time.Time) error {
	return withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		var crewID int64
		err := QuerierFromContext(txCtx, r.pool).QueryRow(txCtx, `
			UPDATE seat_holds h
			SET ended_at = $3, end_reason = $4
			FROM crews c
			JOIN structures st ON st.id = c.structure_id
			WHERE h.id = $1 AND c.id = h.crew_id AND st.owner_user_id = $2 AND h.ended_at IS NULL
			RETURNING h.crew_id
		`, holdID, ownerUserID, now, string(end)).Scan(&crewID)
		if errors.Is(err, pgx.ErrNoRows) {
			err = domain.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("end seat hold %d: %w", holdID, err)
		}
		return r.SettleCrewWakes(txCtx, crewID)
	})
}

func (r *CrewRepo) ListSeatHolds(ctx context.Context, ownerUserID, crewID int64) ([]domain.SeatHold, error) {
	if _, err := r.GetCrew(ctx, ownerUserID, crewID); err != nil {
		return nil, err
	}
	holds := []domain.SeatHold{}
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		hold := domain.SeatHold{CrewID: crewID}
		var seat, countsFor, end string
		var originCrewID, originStructureID *int64
		var originVersion *int
		var originObject, originKey, originConstraint string
		if err := rows.Scan(
			&hold.ID, &seat, &countsFor, &hold.LineageID, &hold.SessionID, &hold.ActionID, &hold.StartedAt, &hold.EndedAt, &end,
			&originCrewID, &originStructureID, &originVersion, &originObject, &originKey, &originConstraint,
		); err != nil {
			return err
		}
		hold.Seat, hold.CountsFor, hold.End = domain.SeatKey(seat), domain.SeatKey(countsFor), domain.SeatHoldEnd(end)
		if originCrewID != nil && originStructureID != nil && originVersion != nil {
			hold.StructureOrigin = &domain.StructureOrigin{
				CrewID:      *originCrewID,
				StructureID: *originStructureID,
				Version:     *originVersion,
				Kind:        domain.StructureObject(originObject),
				Key:         originKey,
				Constraint:  originConstraint,
			}
		}
		holds = append(holds, hold)
		return nil
	}, `
		SELECT h.id, COALESCE(h.seat_key, ''), COALESCE(h.counts_for_key, ''), h.lineage_id, l.current_session_id, h.action_id, h.started_at, h.ended_at, COALESCE(h.end_reason, ''),
		       cl.crew_id, cl.structure_id, cl.version_number, COALESCE(cl.plan_object, ''), COALESCE(cl.plan_key, ''), COALESCE(cl.plan_constraint, '')
		FROM seat_holds h
		LEFT JOIN session_lineages l ON l.id = h.lineage_id
		LEFT JOIN crew_launches cl ON cl.action_id = `+holdLaunchActionIDSQL("h")+`
		WHERE h.crew_id = $1
		ORDER BY h.started_at, h.id
	`, crewID); err != nil {
		return nil, fmt.Errorf("list the seat holds of crew %d: %w", crewID, err)
	}
	return holds, nil
}

func lockOwnedCrew(ctx context.Context, querier Querier, ownerUserID, crewID int64) error {
	var locked int64
	err := querier.QueryRow(ctx, `
		SELECT c.id FROM crews c JOIN structures st ON st.id = c.structure_id
		WHERE c.id = $1 AND st.owner_user_id = $2
		FOR NO KEY UPDATE OF c
	`, crewID, ownerUserID).Scan(&locked)
	if errors.Is(err, pgx.ErrNoRows) {
		err = domain.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("lock crew %d: %w", crewID, err)
	}
	return nil
}
