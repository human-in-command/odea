package messaging

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type RequestLeaveRepository interface {
	ListOpenRequestsForLeavingSession(ctx context.Context, threadID, agentID int64, sessionID *int64, includeNullSession bool) ([]int64, error)
	CloseOpenRequestsOnLeave(ctx context.Context, threadID, agentID int64, sessionID *int64, includeNullSession bool, cause domain.RequestClosedCause, now time.Time) ([]ClosedSessionRequest, error)
}
