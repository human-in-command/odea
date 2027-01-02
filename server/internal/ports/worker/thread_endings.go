package worker

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type ThreadEndingRepository interface {
	FindThreadEnding(ctx context.Context, threadID int64) (domain.ThreadEnding, bool, error)
	MarkQuietThreadTold(ctx context.Context, threadID int64, now time.Time) (bool, error)
	EnterForRequest(ctx context.Context, threadID, sessionID int64, now time.Time) error
	TellSession(ctx context.Context, sessionID int64, line string, now time.Time) error
}
