package structures

import (
	"context"

	"odea/server/internal/domain"
)

type threadAudience interface {
	CanReadThread(ctx context.Context, actor domain.Actor, threadID int64) (bool, error)
	LoadThread(ctx context.Context, threadID int64) (domain.Thread, error)
}
