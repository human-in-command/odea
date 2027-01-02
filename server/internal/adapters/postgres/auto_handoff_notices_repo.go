package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	handoffports "odea/server/internal/ports/handoff"
	launchports "odea/server/internal/ports/launch"
)

var (
	_ handoffports.AutoHandoffNoticeRepository = (*OrchestrationRepo)(nil)
	_ launchports.AutoHandoffNoticeClearer     = (*OrchestrationRepo)(nil)
)

func (r *OrchestrationRepo) ClaimAutoHandoffNotice(ctx context.Context, notice domain.AutoHandoffNotice) (bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	tag, err := q.Exec(ctx, `
		INSERT INTO auto_handoff_notices (
			session_id, owner_user_id, effective_threshold, context_used, noticed_at
		)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (session_id) DO NOTHING
	`, notice.SessionID, notice.OwnerUserID, notice.EffectiveThreshold, notice.ContextUsed, notice.NoticedAt.UTC())
	if err != nil {
		return false, fmt.Errorf("claim auto handoff notice for session %d: %w", notice.SessionID, err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *OrchestrationRepo) GetAutoHandoffNotice(ctx context.Context, sessionID int64) (domain.AutoHandoffNotice, error) {
	q := QuerierFromContext(ctx, r.pool)
	var out domain.AutoHandoffNotice
	err := q.QueryRow(ctx, `
		SELECT session_id, owner_user_id, effective_threshold, context_used, noticed_at
		FROM auto_handoff_notices
		WHERE session_id = $1
	`, sessionID).Scan(&out.SessionID, &out.OwnerUserID, &out.EffectiveThreshold, &out.ContextUsed, &out.NoticedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.AutoHandoffNotice{}, domain.ErrNotFound
		}
		return domain.AutoHandoffNotice{}, fmt.Errorf("get auto handoff notice for session %d: %w", sessionID, err)
	}
	return out, nil
}

func (r *OrchestrationRepo) ConsumeAutoHandoffNotice(ctx context.Context, sessionID int64) (bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	tag, err := q.Exec(ctx, `DELETE FROM auto_handoff_notices WHERE session_id = $1`, sessionID)
	if err != nil {
		return false, fmt.Errorf("consume auto handoff notice for session %d: %w", sessionID, err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *OrchestrationRepo) ClearAutoHandoffNotice(ctx context.Context, sessionID int64) error {
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `DELETE FROM auto_handoff_notices WHERE session_id = $1`, sessionID); err != nil {
		return fmt.Errorf("clear auto handoff notice for session %d: %w", sessionID, err)
	}
	return nil
}

func (r *OrchestrationRepo) ClearAutoHandoffNoticesBatch(ctx context.Context, sessionIDs []int64) error {
	if len(sessionIDs) == 0 {
		return nil
	}
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `DELETE FROM auto_handoff_notices WHERE session_id = ANY($1::bigint[])`, sessionIDs); err != nil {
		return fmt.Errorf("clear auto handoff notices (%d sessions): %w", len(sessionIDs), err)
	}
	return nil
}
