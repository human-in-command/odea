package structures

import (
	"context"

	"odea/server/internal/domain"
)

type threadAudience interface {
	CanReadThread(ctx context.Context, actor domain.Actor, threadID int64) (bool, error)
}
