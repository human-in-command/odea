package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

func (r *CrewRepo) HoldSeat(ctx context.Context, ownerUserID, crewID int64, seat domain.SeatKey, sessionID int64, now time.Time) (int64, error) {
	var holdID int64
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		querier := QuerierFromContext(txCtx, r.pool)
		if err := requireOwnedCrew(txCtx, querier, ownerUserID, crewID); err != nil {
			return err
		}
		var lineageID int64
		err := querier.QueryRow(txCtx, `
			SELECT held.lineage_id
			FROM sessions held
			JOIN session_lineages l ON l.id = held.lineage_id AND l.current_session_id = held.id
			WHERE held.id = $1 AND held.ended_at IS NULL AND `+sessionOwnerUserIDSQL("$1")+` = $2
			FOR SHARE OF held
		`, sessionID, ownerUserID).Scan(&lineageID)
		if errors.Is(err, pgx.ErrNoRows) {
			err = domain.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("read the lineage of session %d: %w", sessionID, err)
		}
		err = querier.QueryRow(txCtx, `
			INSERT INTO seat_holds (crew_id, seat_key, lineage_id, started_at)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (lineage_id) WHERE ended_at IS NULL DO NOTHING
			RETURNING id
		`, crewID, string(seat), lineageID, now).Scan(&holdID)
		if errors.Is(err, pgx.ErrNoRows) {
			err = domain.ErrConflict
		}
		if err != nil {
			return fmt.Errorf("hold seat %s of crew %d for session %d: %w", seat, crewID, sessionID, err)
		}
		return nil
	})
	return holdID, err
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
	querier := QuerierFromContext(ctx, r.pool)
	if err := requireOwnedCrew(ctx, querier, ownerUserID, crewID); err != nil {
		return nil, err
	}
	holds := []domain.SeatHold{}
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		hold := domain.SeatHold{CrewID: crewID}
		var seat, end string
		if err := rows.Scan(&hold.ID, &seat, &hold.LineageID, &hold.SessionID, &hold.StartedAt, &hold.EndedAt, &end); err != nil {
			return err
		}
		hold.Seat, hold.End = domain.SeatKey(seat), domain.SeatHoldEnd(end)
		holds = append(holds, hold)
		return nil
	}, `
		SELECT h.id, h.seat_key, h.lineage_id, l.current_session_id, h.started_at, h.ended_at, COALESCE(h.end_reason, '')
		FROM seat_holds h
		JOIN session_lineages l ON l.id = h.lineage_id
		WHERE h.crew_id = $1
		ORDER BY h.started_at, h.id
	`, crewID); err != nil {
		return nil, fmt.Errorf("list the seat holds of crew %d: %w", crewID, err)
	}
	return holds, nil
}

func requireOwnedCrew(ctx context.Context, querier Querier, ownerUserID, crewID int64) error {
	var owned bool
	if err := querier.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM crews c JOIN structures st ON st.id = c.structure_id
		               WHERE c.id = $1 AND st.owner_user_id = $2)
	`, crewID, ownerUserID).Scan(&owned); err != nil {
		return fmt.Errorf("read the owner of crew %d: %w", crewID, err)
	}
	if !owned {
		return fmt.Errorf("crew %d: %w", crewID, domain.ErrNotFound)
	}
	return nil
}
