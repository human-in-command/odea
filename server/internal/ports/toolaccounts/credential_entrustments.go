package toolaccounts

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type CredentialEntrustmentRepository interface {
	RecordEntrustment(ctx context.Context, request domain.CredentialEntrustment) (stored KeyEntrustment, created bool, err error)
	LockEntrustment(ctx context.Context, ownerUserID, requestID int64) (KeyEntrustment, error)
	LockEntrustmentByAction(ctx context.Context, actionID int64) (KeyEntrustment, error)
	SaveEntrustment(ctx context.Context, request domain.CredentialEntrustment) error
	ExpireEntrustments(ctx context.Context, now time.Time) ([]KeyEntrustment, error)
	RecordEntrustmentProviderAnswer(ctx context.Context, accountID int64, answer domain.CredentialState) (KeyEntrustment, error)
}
