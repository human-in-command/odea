package structures

import (
	"context"

	"odea/server/internal/domain"
)

type ThreadReader interface {
	ThreadReadAccess(ctx context.Context, actor domain.Actor, threadID int64) (domain.ThreadReadAccess, error)
}
