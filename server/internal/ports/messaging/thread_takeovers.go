package messaging

import (
	"context"

	"odea/server/internal/domain"
)

type ThreadTakeoverRepository interface {
	ListThreadTakeovers(ctx context.Context, userID, threadID int64, sessionIDs []int64) ([]domain.SessionTakeover, error)
}
