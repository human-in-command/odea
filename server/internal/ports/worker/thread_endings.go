package worker

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type ThreadEndingRepository interface {
	FindThreadEnding(ctx context.Context, threadID int64) (domain.ThreadEnding, bool, error)
	MarkQuietThreadTold(ctx context.Context, threadID int64, now time.Time) (bool, error)
	TellSession(ctx context.Context, sessionID int64, line string, now time.Time) error
}
