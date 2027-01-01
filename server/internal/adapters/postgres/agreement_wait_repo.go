package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	structuresports "odea/server/internal/ports/structures"
)

var _ structuresports.AgreementWaitRepository = (*CrewRepo)(nil)

func (r *CrewRepo) ListAgreementWaits(ctx context.Context, crewID int64) ([]domain.AgreementWait, error) {
	pending, err := r.ListPendingAgreements(ctx, crewID)
	if err != nil || len(pending) == 0 {
		return nil, err
	}
	kept := map[int64]domain.AgreementWait{}
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var agreementID int64
		var wait domain.AgreementWait
		var seat string
		var remindedAt *time.Time
		var left []string
		err := rows.Scan(&agreementID, &seat, &wait.AskedAt, &remindedAt, &left, &wait.Told)
		wait.Seat, wait.RemindedAt, wait.LeftSeats = domain.SeatKey(seat), derefTime(remindedAt), seatKeys(left)
		kept[agreementID] = wait
		return err
	}, `
		SELECT agreement_id, COALESCE(seat_key, ''), asked_at, reminded_at, left_seats, told_lineages
		FROM seat_waits WHERE crew_id = $1 AND agreement_id IS NOT NULL
	`, crewID); err != nil {
		return nil, fmt.Errorf("list since when the agreements of crew %d wait: %w", crewID, err)
	}
	waits := make([]domain.AgreementWait, 0, len(pending))
	for _, agreement := range pending {
		wait, isKept := kept[agreement.ID]
		if !isKept {
			wait.AskedAt = agreement.CreatedAt
		}
		wait.Agreement = agreement
		waits = append(waits, wait)
	}
	return waits, nil
}

func (r *CrewRepo) SaveAgreementWait(ctx context.Context, wait domain.AgreementWait) error {
	told := wait.Told
	if told == nil {
		told = []int64{}
	}
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		INSERT INTO seat_waits (crew_id, agreement_id, seat_key, asked_at, reminded_at, left_seats, told_lineages)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (agreement_id) WHERE agreement_id IS NOT NULL
		DO UPDATE SET seat_key = EXCLUDED.seat_key, asked_at = EXCLUDED.asked_at, reminded_at = EXCLUDED.reminded_at,
		              left_seats = EXCLUDED.left_seats, told_lineages = EXCLUDED.told_lineages
	`, wait.Agreement.CrewID, wait.Agreement.ID, nonEmptyStringPtr(string(wait.Seat)), wait.AskedAt, timeOrNull(wait.RemindedAt), seatTexts(wait.LeftSeats), told); err != nil {
		return fmt.Errorf("keep since when agreement %d waits: %w", wait.Agreement.ID, err)
	}
	return nil
}

func (r *CrewRepo) ListSeatPauses(ctx context.Context, crewID int64) (map[int64]domain.OwnerPause, error) {
	pauses := map[int64]domain.OwnerPause{}
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var lineageID int64
		var pause domain.OwnerPause
		var resumedAt *time.Time
		err := rows.Scan(&lineageID, &pause.IsWaiting, &resumedAt)
		pause.ResumedAt = derefTime(resumedAt)
		pauses[lineageID] = pause
		return err
	}, `
		WITH followed AS (
			SELECT st.owner_user_id FROM crews c JOIN structures st ON st.id = c.structure_id WHERE c.id = $1
		)
		SELECT held.lineage_id, `+ownerPauseSQL("held", "NULL::timestamptz")+`
		FROM seat_holds held
		WHERE held.crew_id = $1 AND held.lineage_id IS NOT NULL AND held.ended_at IS NULL
	`, crewID); err != nil {
		return nil, fmt.Errorf("list who waits for the owner in crew %d: %w", crewID, err)
	}
	return pauses, nil
}

func seatKeys(texts []string) []domain.SeatKey {
	var keys []domain.SeatKey
	for _, text := range texts {
		keys = append(keys, domain.SeatKey(text))
	}
	return keys
}

func seatTexts(keys []domain.SeatKey) []string {
	texts := make([]string, 0, len(keys))
	for _, key := range keys {
		texts = append(texts, string(key))
	}
	return texts
}

func timeOrNull(moment time.Time) *time.Time {
	if moment.IsZero() {
		return nil
	}
	return &moment
}
