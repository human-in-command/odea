package messaging

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type ThreadOpenRequestsRepository interface {
	AutoCloseReplyRequest(ctx context.Context, replyToMessageID, agentID, sessionID int64, result string, now time.Time) (domain.RequestStatus, bool, error)
	ListOpenThreadRequestIDsForActor(ctx context.Context, threadID, agentID int64, sessionID *int64) ([]int64, error)
}
