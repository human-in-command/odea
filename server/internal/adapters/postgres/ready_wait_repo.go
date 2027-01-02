package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	structuresports "odea/server/internal/ports/structures"
)

var _ structuresports.ReadyWaitRepository = (*CrewRepo)(nil)

func (r *CrewRepo) ListReadyWaits(ctx context.Context, changeID, crewID int64) ([]domain.ReadyWait, error) {
	var waits []domain.ReadyWait
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var wait domain.ReadyWait
		var awaited, seat string
		var remindedAt *time.Time
		var left []string
		err := rows.Scan(&awaited, &seat, &wait.AskedAt, &remindedAt, &left, &wait.Told)
		wait.For, wait.Seat, wait.RemindedAt, wait.LeftSeats = domain.SeatKey(awaited), domain.SeatKey(seat), derefTime(remindedAt), seatKeys(left)
		waits = append(waits, wait)
		return err
	}, `
		SELECT ready_seat_key, COALESCE(seat_key, ''), asked_at, reminded_at, left_seats, told_lineages
		FROM seat_waits WHERE change_id = $1 AND crew_id = $2
		ORDER BY id
	`, changeID, crewID); err != nil {
		return nil, fmt.Errorf("list who was reminded that crew %d waits: %w", crewID, err)
	}
	return waits, nil
}

func (r *CrewRepo) SaveReadyWait(ctx context.Context, changeID, crewID int64, wait domain.ReadyWait) error {
	told := wait.Told
	if told == nil {
		told = []int64{}
	}
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		INSERT INTO seat_waits (crew_id, change_id, ready_seat_key, seat_key, asked_at, reminded_at, left_seats, told_lineages)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (change_id, crew_id, ready_seat_key) WHERE change_id IS NOT NULL
		DO UPDATE SET seat_key = EXCLUDED.seat_key, asked_at = EXCLUDED.asked_at, reminded_at = EXCLUDED.reminded_at,
		              left_seats = EXCLUDED.left_seats, told_lineages = EXCLUDED.told_lineages
	`, crewID, changeID, string(wait.For), nonEmptyStringPtr(string(wait.Seat)), wait.AskedAt, timeOrNull(wait.RemindedAt), seatTexts(wait.LeftSeats), told); err != nil {
		return fmt.Errorf("keep since when crew %d waits for seat %s: %w", crewID, wait.For, err)
	}
	return nil
}
