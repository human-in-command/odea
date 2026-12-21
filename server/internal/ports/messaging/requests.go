package messaging

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// RequestRepository manages request status tracking and withdrawal.
type RequestRepository interface {
	CreateRequestStatus(ctx context.Context, rs domain.RequestStatus) (domain.RequestStatus, error)
	ListRequestStatusesByMessages(ctx context.Context, messageIDs []int64) (map[int64][]domain.RequestStatus, error)
	GetRequestStatusForActor(ctx context.Context, messageID, agentID int64, sessionID *int64) (domain.RequestStatus, error)
	UpdateRequestStatus(ctx context.Context, id int64, startedAt *time.Time, etaMinutes *int, doneAt *time.Time, result *string) (domain.RequestStatus, error)
	CountPendingRequests(ctx context.Context, threadID int64) (int, error)
	WithdrawRequest(ctx context.Context, messageID, withdrawnByAgentID int64, reason string, now time.Time) (domain.Message, error)
}
