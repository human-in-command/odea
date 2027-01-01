package messaging

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type ReceiptRepository interface {
	UpsertThreadReceipt(ctx context.Context, r domain.ThreadReceipt) error
	SeedThreadReceipt(ctx context.Context, r domain.ThreadReceipt) error
	GetThreadReceiptUpto(ctx context.Context, sessionID, threadID int64) (int64, error)
	GetSessionLiveness(ctx context.Context, sessionID int64) (domain.SessionLiveness, error)
}

type MessageDeliveryRepository interface {
	ListUnreceivedMessages(ctx context.Context, sessionID, agentID int64, startedAt time.Time, threadID, readsFrom, floor int64, limit int) ([]domain.UnreceivedMessage, int, error)
	GetDefaultReplyTo(ctx context.Context, threadID, authorAgentID, readsFrom, receivedUpto int64) (*int64, error)
	MarkRequestStatusesReceived(ctx context.Context, agentID, sessionID int64, messageIDs []int64, mode string, at time.Time) error
}
