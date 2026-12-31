package content

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type SecretApprovalRepository interface {
	RecordSecretApproval(ctx context.Context, rec domain.SecretRecord, env domain.SecretEnvelope, approval domain.SecretApproval) (domain.SecretRecord, error)
	LockSecretApproval(ctx context.Context, ownerUserID, secretID int64) (domain.SecretApproval, error)
	ReleaseSecret(ctx context.Context, approval domain.SecretApproval, messageID int64) error
	CloseSecretApproval(ctx context.Context, secretID int64, state domain.SecretShareApprovalState, answeredBy *int64, now time.Time) (bool, error)
	NotifySecretSender(ctx context.Context, approval domain.SecretApproval, line string, now time.Time) error
}
