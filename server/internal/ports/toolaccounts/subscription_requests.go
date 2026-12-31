package toolaccounts

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type SubscriptionRequestRepository interface {
	RecordRequest(ctx context.Context, request domain.SubscriptionRequest) (stored SubscriptionRequest, created bool, err error)
	LockRequest(ctx context.Context, ownerUserID, requestID int64) (SubscriptionRequest, error)
	LockRequestByAction(ctx context.Context, actionID int64) (SubscriptionRequest, error)
	SaveRequest(ctx context.Context, request domain.SubscriptionRequest) error
	ExpireRequests(ctx context.Context, now time.Time) ([]SubscriptionRequest, error)
	RecordProviderAnswer(ctx context.Context, accountID int64, answer domain.CredentialState) (SubscriptionRequest, error)
}
