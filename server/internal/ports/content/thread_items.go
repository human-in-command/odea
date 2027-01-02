package content

import (
	"context"

	"odea/server/internal/domain"
)

type ThreadItemRepository interface {
	FindThreadItemBound(ctx context.Context, threadID, agentID, sessionID int64) (domain.ThreadItemBound, error)
	ListThreadItems(ctx context.Context, threadID int64, kind domain.ThreadItemKind, itemIDs []int64) (map[int64]domain.ThreadItem, error)
	IsDeckReachable(ctx context.Context, agentID, sessionID, deckID int64) (bool, error)
}
