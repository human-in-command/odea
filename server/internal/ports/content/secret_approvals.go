package content

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type SecretApprovalRepository interface {
	RecordSecretApproval(ctx context.Context, rec domain.SecretRecord, env domain.SecretEnvelope, approval domain.SecretShareApproval) (domain.SecretRecord, error)
	LockSecretApproval(ctx context.Context, ownerUserID, secretID int64) (domain.SecretShareApproval, error)
	ReleaseSecret(ctx context.Context, approval domain.SecretShareApproval, messageID int64) error
	CloseSecretApproval(ctx context.Context, secretID int64, state domain.SecretShareApprovalState, answeredBy *int64, now time.Time) (bool, error)
	NotifySecretSender(ctx context.Context, approval domain.SecretShareApproval, line string, now time.Time) error
}
