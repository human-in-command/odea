package messaging

import (
	"context"

	"odea/server/internal/domain"
)

// MessageRepository persists and queries thread messages and files.
type MessageRepository interface {
	CreateMessage(ctx context.Context, m domain.Message) (domain.Message, error)
	AttachFilesToMessage(ctx context.Context, threadID, messageID, authorAgentID int64, isOperator bool, attachmentIDs []int64) ([]domain.MessageFile, error)
	ListMessageFiles(ctx context.Context, messageIDs []int64) (map[int64][]domain.MessageFile, error)
	GetMessage(ctx context.Context, messageID int64) (domain.Message, error)
	ListMessages(ctx context.Context, filter domain.MessageFilter) ([]domain.Message, int, error)
	ListThreadRequests(ctx context.Context, threadID, readsFrom int64, state string, limit int, afterID, beforeID int64) ([]domain.Message, int, error)
	ListMyRequests(ctx context.Context, filter domain.MyRequestFilter) ([]domain.MyRequestItem, int, error)
}
