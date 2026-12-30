package orchestration

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type SessionTerminationRequestRepository interface {
	RecordTerminationRequest(ctx context.Context, req domain.SessionTerminationRequest) (stored domain.SessionTerminationRequest, created bool, err error)
	ListPendingTerminationRequests(ctx context.Context, ownerUserID int64) ([]domain.SessionTerminationRequest, error)
	LockTerminationRequest(ctx context.Context, ownerUserID, requestID int64) (domain.SessionTerminationRequest, error)
	AnswerTerminationRequest(ctx context.Context, requestID int64, state domain.SessionTerminationRequestState, answeredBy int64, now time.Time) error
	NotifyTerminationRequester(ctx context.Context, requesterSessionID int64, line string, now time.Time) error
}
