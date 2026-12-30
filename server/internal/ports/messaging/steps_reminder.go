package messaging

import (
	"context"
	"time"
)

type StepsReminderRepository interface {
	LastThreadStepsUpdate(ctx context.Context, threadID int64) (*time.Time, error)
	HasDelegatedSessionEndedSince(ctx context.Context, threadID int64, since time.Time) (bool, error)
	HasStepsReminderSince(ctx context.Context, threadID, sessionID int64, since time.Time) (bool, error)
}
