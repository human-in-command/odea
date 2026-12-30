package worker

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type SecretApprovalRepository interface {
	ListPendingSecretApprovals(ctx context.Context) ([]domain.SecretShareApproval, error)
	CloseSecretApproval(ctx context.Context, secretID int64, state domain.SecretShareApprovalState, answeredBy *int64, now time.Time) (bool, error)
}
