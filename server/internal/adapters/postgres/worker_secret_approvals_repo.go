package postgres

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
	workerports "odea/server/internal/ports/worker"
)

var _ workerports.SecretApprovalRepository = (*WorkerRepo)(nil)

func (r *WorkerRepo) ListPendingSecretApprovals(ctx context.Context) ([]domain.SecretShareApproval, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, secretApprovalSelect+` WHERE ap.state = 'pending' ORDER BY sec.expires_at, ap.secret_id`)
	if err != nil {
		return nil, fmt.Errorf("list pending secret share approvals: %w", err)
	}
	defer rows.Close()
	out := []domain.SecretShareApproval{}
	for rows.Next() {
		approval, _, err := scanSecretApproval(rows)
		if err != nil {
			return nil, fmt.Errorf("scan pending secret share approval: %w", err)
		}
		approval.Note = nil
		out = append(out, approval)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate pending secret share approvals: %w", err)
	}
	return out, nil
}

func (r *WorkerRepo) CloseSecretApproval(ctx context.Context, secretID int64, state domain.SecretShareApprovalState, answeredBy *int64, now time.Time) (bool, error) {
	return closeSecretApproval(ctx, QuerierFromContext(ctx, r.pool), secretID, state, answeredBy, now)
}
