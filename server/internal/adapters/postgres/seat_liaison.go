package postgres

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

func liaisonSessionSQL(session string) string {
	return `EXISTS (SELECT 1 FROM availabilities av WHERE av.liaison_session_id = ` + session + ` AND av.revoked_at IS NULL)`
}

func freeSeatOfLiaison(ctx context.Context, querier Querier, crypto contentCrypto, sessionID *int64, now time.Time) error {
	if sessionID == nil {
		return nil
	}
	var holdID int64
	err := querier.QueryRow(ctx, `
		UPDATE seat_holds h
		SET ended_at = $2, end_reason = $3
		FROM session_lineages l
		WHERE l.id = h.lineage_id AND l.current_session_id = $1 AND h.ended_at IS NULL AND `+liaisonSessionSQL("$1")+`
		RETURNING h.id
	`, *sessionID, now, string(domain.SeatHoldFreedByOwner)).Scan(&holdID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("free the place of liaison session %d: %w", *sessionID, err)
	}
	if err := settleSessionWakes(ctx, querier, crypto, *sessionID); err != nil {
		return err
	}
	left, _, err := lastSeatHold(ctx, querier, "h.id", holdID)
	if err != nil || left.hold.Seat == "" {
		return err
	}
	seat, _, _, err := readCrewSeat(ctx, querier, crypto, left.ownerUserID, left.hold.CrewID, left.hold.Seat)
	if err != nil {
		return err
	}
	return signalCurrentRelay(ctx, querier, crypto, *sessionID, domain.LineToLiaisonLeavingSeat(cmp.Or(seat.Name, string(left.hold.Seat))), now)
}
