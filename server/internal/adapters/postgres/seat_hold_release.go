package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

func freeEndedSeats(ctx context.Context, querier Querier, now time.Time, sessionIDs ...int64) error {
	ends := map[int64]domain.SeatHoldEnd{}
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var holdID int64
		var reason string
		var abandoned bool
		if err := rows.Scan(&holdID, &reason, &abandoned); err != nil {
			return err
		}
		ends[holdID] = domain.SeatHoldEndOfSession(domain.SessionEndReason(reason), abandoned)
		return nil
	}, `
		SELECT h.id, held.end_reason,
		       EXISTS (SELECT 1 FROM handoffs gone
		               WHERE gone.session_id = held.id AND gone.state = 'abandoned' AND gone.abandoned_at > held.ended_at
		                 AND COALESCE(gone.abandon_cause, '') <> ALL($2::text[]))
		FROM seat_holds h
		JOIN session_lineages l ON l.id = h.lineage_id
		JOIN sessions held ON held.id = l.current_session_id
		WHERE h.ended_at IS NULL AND held.ended_at IS NOT NULL AND held.id = ANY($1::bigint[])
		  AND NOT EXISTS (SELECT 1 FROM handoffs next
		                  WHERE next.session_id = held.id AND next.state IN ('handoff_note', 'launch', 'hibernated'))
		ORDER BY h.id
		FOR NO KEY UPDATE OF h
	`, sessionIDs, []string{string(domain.HandoffAbandonSessionEnded), string(domain.HandoffAbandonSleepCancelled)}); err != nil {
		return fmt.Errorf("find the places left by sessions %v: %w", sessionIDs, err)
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

func freeEndedSeatsOfMachine(ctx context.Context, querier Querier, machineID int64, now time.Time) error {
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
		WHERE h.ended_at IS NULL AND held.ended_at IS NOT NULL AND a.machine_id = $1
	`, machineID); err != nil {
		return fmt.Errorf("find the seated sessions of machine %d: %w", machineID, err)
	}
	return freeEndedSeats(ctx, querier, now, sessionIDs...)
}

func (r *WorkerRepo) FreeUnclaimedSeats(ctx context.Context, finishedBefore, now time.Time) (int, error) {
	tag, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		UPDATE seat_holds h
		SET ended_at = $2, end_reason = $3
		FROM actions act
		WHERE act.id = h.action_id AND h.lineage_id IS NULL AND h.ended_at IS NULL
		  AND act.state NOT IN ('requested', 'in_progress') AND act.finished_at < $1
	`, finishedBefore, now, string(domain.SeatHoldLaunchFailed))
	if err != nil {
		return 0, fmt.Errorf("free the places of launches that brought no session: %w", err)
	}
	return int(tag.RowsAffected()), nil
}
