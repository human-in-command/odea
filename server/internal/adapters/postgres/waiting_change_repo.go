package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	structuresports "odea/server/internal/ports/structures"
)

var _ structuresports.WaitingChangeRepository = (*CrewRepo)(nil)

func (r *CrewRepo) GetWaitingChange(ctx context.Context, crewID int64) (*domain.WaitingCrewChange, error) {
	found, err := r.listWaitingChanges(ctx, &crewID)
	if err != nil || len(found) == 0 {
		return nil, err
	}
	waiting := found[0]
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var asked domain.SeatReadiness
		var seat string
		if err := rows.Scan(&asked.HoldID, &seat, &asked.AskedAt, &asked.ReadyAt, &asked.SaidBy); err != nil {
			return err
		}
		asked.Seat = domain.SeatKey(seat)
		waiting.Asked = append(waiting.Asked, asked)
		return nil
	}, `
		SELECT hold_id, seat_key, asked_at, ready_at, said_by_session
		FROM structure_change_seats WHERE change_id = $1 AND crew_id = $2
		ORDER BY hold_id
	`, waiting.ChangeID, crewID); err != nil {
		return nil, fmt.Errorf("read which seats of crew %d are ready: %w", crewID, err)
	}
	return &waiting, nil
}

func (r *CrewRepo) ListWaitingChanges(ctx context.Context) ([]domain.WaitingCrewChange, error) {
	return r.listWaitingChanges(ctx, nil)
}

func (r *CrewRepo) listWaitingChanges(ctx context.Context, crewID *int64) ([]domain.WaitingCrewChange, error) {
	var found []domain.WaitingCrewChange
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var waiting domain.WaitingCrewChange
		var gesture string
		if err := rows.Scan(&waiting.ChangeID, &waiting.CrewID, &waiting.OwnerUserID, &waiting.StructureID, &waiting.Version, &gesture, &waiting.Since, &waiting.DecidedBy); err != nil {
			return err
		}
		waiting.Gesture = domain.CrewChangeGesture(gesture)
		found = append(found, waiting)
		return nil
	}, `
		SELECT ch.id, touched.crew_id, st.owner_user_id, ch.structure_id, ch.version_number, ch.gesture,
		       COALESCE(ch.closed_at, ch.created_at),
		       CASE WHEN NOT EXISTS (SELECT 1 FROM structure_change_answers answer WHERE answer.change_id = ch.id) THEN ch.author_session_id END
		FROM structure_change_crews touched
		JOIN structure_changes ch ON ch.id = touched.change_id
		JOIN structures st ON st.id = ch.structure_id
		WHERE touched.state = 'waiting' AND ($1::bigint IS NULL OR touched.crew_id = $1)
		ORDER BY ch.id, touched.crew_id
	`, crewID); err != nil {
		return nil, fmt.Errorf("read the changes that wait in crews: %w", err)
	}
	return found, nil
}

func (r *CrewRepo) SettleCrewChange(ctx context.Context, changeID, crewID int64, state domain.CrewChangeState, now time.Time) error {
	tag, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		UPDATE structure_change_crews SET state = $3, settled_at = $4
		WHERE change_id = $1 AND crew_id = $2 AND state = 'waiting'
	`, changeID, crewID, string(state), now)
	if err == nil && tag.RowsAffected() == 0 {
		err = domain.ErrConflict
	}
	if err != nil {
		return fmt.Errorf("settle the change %d in crew %d: %w", changeID, crewID, err)
	}
	return nil
}

func (r *CrewRepo) CancelWaitingRemoval(ctx context.Context, changeID, crewID int64, now time.Time) error {
	querier := QuerierFromContext(ctx, r.pool)
	if _, err := querier.Exec(ctx, `
		DELETE FROM seat_waits WHERE change_id = $1 AND crew_id = $2
	`, changeID, crewID); err != nil {
		return fmt.Errorf("drop seat waits of cancelled removal %d in crew %d: %w", changeID, crewID, err)
	}
	if _, err := querier.Exec(ctx, `
		DELETE FROM structure_change_seats WHERE change_id = $1 AND crew_id = $2
	`, changeID, crewID); err != nil {
		return fmt.Errorf("drop ready marks of cancelled removal %d in crew %d: %w", changeID, crewID, err)
	}
	return r.SettleCrewChange(ctx, changeID, crewID, domain.CrewChangeReplaced, now)
}

func (r *CrewRepo) SaveReadiness(ctx context.Context, changeID, crewID int64, asked []domain.SeatReadiness) error {
	for _, seat := range asked {
		if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
			INSERT INTO structure_change_seats (change_id, crew_id, hold_id, seat_key, asked_at, ready_at, said_by_session)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (change_id, crew_id, hold_id) DO UPDATE
			SET ready_at = COALESCE(structure_change_seats.ready_at, EXCLUDED.ready_at),
			    said_by_session = CASE WHEN structure_change_seats.ready_at IS NULL THEN EXCLUDED.said_by_session ELSE structure_change_seats.said_by_session END
		`, changeID, crewID, seat.HoldID, string(seat.Seat), seat.AskedAt, seat.ReadyAt, seat.SaidBy); err != nil {
			return fmt.Errorf("record whether seat %s of crew %d is ready: %w", seat.Seat, crewID, err)
		}
	}
	return nil
}
