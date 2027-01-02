package postgres

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
	handoffports "odea/server/internal/ports/handoff"
)

var _ handoffports.AutoHandoffQueueRepository = (*OrchestrationRepo)(nil)

func (r *OrchestrationRepo) EnqueueAutoHandoff(ctx context.Context, sessionID, ownerUserID int64, queuedAt time.Time) (bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	tag, err := q.Exec(ctx, `
		INSERT INTO auto_handoff_queue (session_id, owner_user_id, queued_at)
		VALUES ($1, $2, $3)
		ON CONFLICT (session_id) DO NOTHING
	`, sessionID, ownerUserID, queuedAt.UTC())
	if err != nil {
		return false, fmt.Errorf("enqueue auto handoff for session %d: %w", sessionID, err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *OrchestrationRepo) DequeueAutoHandoffsBatch(ctx context.Context, sessionIDs []int64) error {
	if len(sessionIDs) == 0 {
		return nil
	}
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `
		DELETE FROM auto_handoff_queue q
		WHERE q.session_id = ANY($1::bigint[])
		  AND NOT EXISTS (
		      SELECT 1 FROM handoffs h
		      WHERE h.session_id = q.session_id
		        AND h.state = 'handoff_note'
		        AND h.deposited_at IS NOT NULL
		  )
	`, sessionIDs); err != nil {
		return fmt.Errorf("dequeue auto handoffs (%d sessions): %w", len(sessionIDs), err)
	}
	return nil
}

func (r *OrchestrationRepo) ListAutoHandoffQueue(ctx context.Context) ([]domain.AutoHandoffQueueEntry, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT session_id, owner_user_id, queued_at, seq
		FROM auto_handoff_queue
		ORDER BY owner_user_id ASC, queued_at ASC, seq ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list auto handoff queue: %w", err)
	}
	defer rows.Close()
	return scanAutoHandoffQueueEntries(rows)
}

func (r *OrchestrationRepo) ListAutoHandoffQueueByOwner(ctx context.Context, ownerUserID int64) ([]domain.AutoHandoffQueueEntry, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT session_id, owner_user_id, queued_at, seq
		FROM auto_handoff_queue
		WHERE owner_user_id = $1
		ORDER BY queued_at ASC, seq ASC
	`, ownerUserID)
	if err != nil {
		return nil, fmt.Errorf("list auto handoff queue for owner %d: %w", ownerUserID, err)
	}
	defer rows.Close()
	return scanAutoHandoffQueueEntries(rows)
}

func (r *OrchestrationRepo) GetOwnerLastAutoHandoffAt(ctx context.Context, ownerUserID int64) (*time.Time, error) {
	q := QuerierFromContext(ctx, r.pool)
	var lastAt *time.Time
	if err := q.QueryRow(ctx, `
		SELECT MAX(requested_at)
		FROM handoffs
		WHERE trigger_kind = 'auto'
		  AND owner_user_id = $1
		  AND NOT (state = 'handoff_note' AND deposited_at IS NOT NULL)
	`, ownerUserID).Scan(&lastAt); err != nil {
		return nil, fmt.Errorf("get last auto handoff for owner %d: %w", ownerUserID, err)
	}
	return lastAt, nil
}

type autoHandoffQueueRows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
}

func scanAutoHandoffQueueEntries(rows autoHandoffQueueRows) ([]domain.AutoHandoffQueueEntry, error) {
	out := make([]domain.AutoHandoffQueueEntry, 0)
	for rows.Next() {
		var e domain.AutoHandoffQueueEntry
		if err := rows.Scan(&e.SessionID, &e.OwnerUserID, &e.QueuedAt, &e.Seq); err != nil {
			return nil, fmt.Errorf("scan auto handoff queue entry: %w", err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate auto handoff queue: %w", err)
	}
	return out, nil
}
