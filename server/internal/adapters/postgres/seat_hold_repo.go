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
		SELECT seat_key, count(*) FROM seat_holds WHERE crew_id = $1 AND ended_at IS NULL GROUP BY seat_key
	`, crewID); err != nil {
		return nil, fmt.Errorf("count the seat holds of crew %d: %w", crewID, err)
	}
	return counts, nil
}

func (r *CrewRepo) ReserveSeat(ctx context.Context, ownerUserID, crewID int64, seat domain.SeatKey, actionID int64, now time.Time) (int64, error) {
	var holdID int64
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		querier := QuerierFromContext(txCtx, r.pool)
		if err := lockOwnedCrew(txCtx, querier, ownerUserID, crewID); err != nil {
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

func (r *CrewRepo) HoldSeat(ctx context.Context, ownerUserID, crewID int64, seat domain.SeatKey, sessionID int64, now time.Time) (int64, error) {
	var holdID int64
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		querier := QuerierFromContext(txCtx, r.pool)
		if err := lockOwnedCrew(txCtx, querier, ownerUserID, crewID); err != nil {
			return err
		}
		lineageID, err := lockSeatHolderLineage(txCtx, querier, ownerUserID, sessionID)
		if err != nil {
			return err
		}
		holdID, err = insertSeatHold(txCtx, querier, domain.SeatHold{CrewID: crewID, Seat: seat, LineageID: &lineageID, StartedAt: now})
		return err
	})
	return holdID, err
}

func (r *CrewRepo) FillSeatReservation(ctx context.Context, ownerUserID, actionID, sessionID int64) error {
	return withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		querier := QuerierFromContext(txCtx, r.pool)
		lineageID, err := lockSeatHolderLineage(txCtx, querier, ownerUserID, sessionID)
		if err != nil {
			return err
		}
		var holdID int64
		var elsewhere bool
		err = querier.QueryRow(txCtx, `
			SELECT h.id, EXISTS (SELECT 1 FROM seat_holds o WHERE o.lineage_id = $3 AND o.ended_at IS NULL)
			FROM seat_holds h
			JOIN crews c ON c.id = h.crew_id
			JOIN structures st ON st.id = c.structure_id
			WHERE h.action_id = $1 AND st.owner_user_id = $2 AND h.lineage_id IS NULL AND h.ended_at IS NULL
			FOR NO KEY UPDATE OF h
		`, actionID, ownerUserID, lineageID).Scan(&holdID, &elsewhere)
		if errors.Is(err, pgx.ErrNoRows) {
			err = domain.ErrNotFound
		} else if err == nil && elsewhere {
			err = domain.ErrConflict
		}
		if err != nil {
			return fmt.Errorf("fill the place reserved by action %d: %w", actionID, err)
		}
		if _, err := querier.Exec(txCtx, `UPDATE seat_holds SET lineage_id = $2 WHERE id = $1`, holdID, lineageID); err != nil {
			return fmt.Errorf("fill the place reserved by action %d: %w", actionID, err)
		}
		return nil
	})
}

func lockSeatHolderLineage(ctx context.Context, querier Querier, ownerUserID, sessionID int64) (int64, error) {
	var lineageID *int64
	var current bool
	err := querier.QueryRow(ctx, `
		SELECT held.lineage_id,
		       NOT EXISTS (SELECT 1 FROM session_lineages l WHERE l.id = held.lineage_id AND l.current_session_id <> held.id)
		FROM sessions held
		WHERE held.id = $1 AND held.ended_at IS NULL AND `+sessionOwnerUserIDSQL("$1")+` = $2
		FOR NO KEY UPDATE OF held
	`, sessionID, ownerUserID).Scan(&lineageID, &current)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !current) {
		err = domain.ErrNotFound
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
		INSERT INTO seat_holds (crew_id, seat_key, lineage_id, action_id, started_at)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT DO NOTHING
		RETURNING id
	`, hold.CrewID, string(hold.Seat), hold.LineageID, hold.ActionID, hold.StartedAt).Scan(&holdID)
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
		UPDATE seat_holds SET ended_at = now(), end_reason = $3
		WHERE lineage_id = $1 AND ended_at IS NULL
		  AND EXISTS (SELECT 1 FROM seat_holds kept WHERE kept.lineage_id = $2 AND kept.ended_at IS NULL)
	`, from, into, string(domain.SeatHoldMerged)); err != nil {
		return fmt.Errorf("end the place of lineage %d for the one of lineage %d: %w", from, into, err)
	}
	if _, err := querier.Exec(ctx, `UPDATE seat_holds SET lineage_id = $2 WHERE lineage_id = $1`, from, into); err != nil {
		return fmt.Errorf("move the places of lineage %d to lineage %d: %w", from, into, err)
	}
	return nil
}

func (r *CrewRepo) EndSeatHold(ctx context.Context, ownerUserID, holdID int64, end domain.SeatHoldEnd, now time.Time) error {
	tag, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		UPDATE seat_holds h
		SET ended_at = $3, end_reason = $4
		FROM crews c
		JOIN structures st ON st.id = c.structure_id
		WHERE h.id = $1 AND c.id = h.crew_id AND st.owner_user_id = $2 AND h.ended_at IS NULL
	`, holdID, ownerUserID, now, string(end))
	if err != nil {
		return fmt.Errorf("end seat hold %d: %w", holdID, err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("end seat hold %d: %w", holdID, domain.ErrNotFound)
	}
	return nil
}

func (r *CrewRepo) ListSeatHolds(ctx context.Context, ownerUserID, crewID int64) ([]domain.SeatHold, error) {
	if _, err := r.GetCrew(ctx, ownerUserID, crewID); err != nil {
		return nil, err
	}
	holds := []domain.SeatHold{}
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		hold := domain.SeatHold{CrewID: crewID}
		var seat, end string
		if err := rows.Scan(&hold.ID, &seat, &hold.LineageID, &hold.SessionID, &hold.ActionID, &hold.StartedAt, &hold.EndedAt, &end); err != nil {
			return err
		}
		hold.Seat, hold.End = domain.SeatKey(seat), domain.SeatHoldEnd(end)
		holds = append(holds, hold)
		return nil
	}, `
		SELECT h.id, h.seat_key, h.lineage_id, l.current_session_id, h.action_id, h.started_at, h.ended_at, COALESCE(h.end_reason, '')
		FROM seat_holds h
		LEFT JOIN session_lineages l ON l.id = h.lineage_id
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
