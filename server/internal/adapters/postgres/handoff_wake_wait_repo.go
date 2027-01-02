package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	handoffports "odea/server/internal/ports/handoff"
)

var _ handoffports.HibernatedWakeWaitRepository = (*OrchestrationRepo)(nil)

func (r *OrchestrationRepo) RecordHibernatedWakeWait(
	ctx context.Context,
	handoffID int64,
	cause domain.WakeWaitCause,
	threadID int64,
	now time.Time,
) (bool, error) {
	if !cause.Valid() {
		return false, fmt.Errorf("invalid wake wait cause %q", cause)
	}
	querier := QuerierFromContext(ctx, r.pool)
	var threadArg *int64
	if threadID > 0 {
		threadArg = &threadID
	}
	tag, err := querier.Exec(ctx, `
		UPDATE handoffs
		SET wake_wait_cause = $2,
		    wake_waiting_since = COALESCE(wake_waiting_since, $4),
		    wake_thread_id = COALESCE($3::bigint, wake_thread_id)
		WHERE id = $1
		  AND state = 'hibernated'
		  AND wake_wait_cause IS DISTINCT FROM $2
	`, handoffID, string(cause), threadArg, now)
	if err != nil {
		return false, fmt.Errorf("record wake wait on handoff %d: %w", handoffID, err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *OrchestrationRepo) ClearHibernatedWakeWait(ctx context.Context, handoffID int64) error {
	querier := QuerierFromContext(ctx, r.pool)
	if _, err := querier.Exec(ctx, `
		UPDATE handoffs
		SET wake_wait_cause = NULL,
		    wake_waiting_since = NULL,
		    wake_thread_id = NULL
		WHERE id = $1
		  AND wake_wait_cause IS NOT NULL
	`, handoffID); err != nil {
		return fmt.Errorf("clear wake wait on handoff %d: %w", handoffID, err)
	}
	return nil
}

func (r *OrchestrationRepo) ListWaitingHibernatedHandoffs(
	ctx context.Context,
	ownerUserID int64,
) ([]handoffports.WaitingHibernatedHandoff, error) {
	querier := QuerierFromContext(ctx, r.pool)
	query := `
		SELECT h.id,
		       h.session_id,
		       COALESCE(
		           (SELECT t.id
		            FROM threads t
		            JOIN thread_participants tp ON tp.thread_id = t.id
		            WHERE t.id = h.wake_thread_id
		              AND tp.session_id = h.session_id
		              AND t.state = 'open'
		              AND t.archived_at IS NULL
		            LIMIT 1),
		           (SELECT t.id
		            FROM thread_participants tp
		            JOIN threads t ON t.id = tp.thread_id
		            WHERE tp.session_id = h.session_id
		              AND t.state = 'open'
		              AND t.archived_at IS NULL
		            ORDER BY t.id ASC
		            LIMIT 1),
		           0
		       ) AS wake_thread_id,
		       h.wake_wait_cause
		FROM handoffs h
		WHERE h.state = 'hibernated'
		  AND h.wake_wait_cause IS NOT NULL
	`
	const orderSQL = ` ORDER BY h.wake_waiting_since ASC NULLS LAST, h.id ASC`
	rows, err := func() (pgx.Rows, error) {
		if ownerUserID > 0 {
			return querier.Query(ctx, query+` AND `+handoffOwnerUserIDSQL("h")+` = $1`+orderSQL, ownerUserID)
		}
		return querier.Query(ctx, query+orderSQL)
	}()
	if err != nil {
		return nil, fmt.Errorf("list waiting hibernated handoffs: %w", err)
	}
	defer rows.Close()

	out := make([]handoffports.WaitingHibernatedHandoff, 0)
	for rows.Next() {
		var item handoffports.WaitingHibernatedHandoff
		var cause string
		if err := rows.Scan(&item.HandoffID, &item.SessionID, &item.WakeThreadID, &cause); err != nil {
			return nil, fmt.Errorf("scan waiting hibernated handoff: %w", err)
		}
		item.Cause = domain.WakeWaitCause(cause)
		out = append(out, item)
	}
	return out, rows.Err()
}
