package postgres

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
)

func liaisonSessionSQL(session string) string {
	return `EXISTS (SELECT 1 FROM availabilities av WHERE av.liaison_session_id = ` + session + ` AND av.revoked_at IS NULL)`
}

func freeSeatOfLiaison(ctx context.Context, querier Querier, sessionID *int64, now time.Time) error {
	if sessionID == nil {
		return nil
	}
	if _, err := querier.Exec(ctx, `
		UPDATE seat_holds h
		SET ended_at = $2, end_reason = $3
		FROM session_lineages l
		WHERE l.id = h.lineage_id AND l.current_session_id = $1 AND h.ended_at IS NULL AND `+liaisonSessionSQL("$1")+`
	`, *sessionID, now, string(domain.SeatHoldFreedByOwner)); err != nil {
		return fmt.Errorf("free the place of liaison session %d: %w", *sessionID, err)
	}
	return nil
}
