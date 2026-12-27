package session

import (
	"context"

	"odea/server/internal/domain"
)

type SessionTakeoverRepository interface {
	ListSessionTakeoverSources(ctx context.Context, userID int64, sessionIDs []int64) ([]domain.SessionTakeover, error)
	ListSessionTakeoversByCode(ctx context.Context, userID int64, codes []string) ([]domain.SessionTakeover, error)
}
