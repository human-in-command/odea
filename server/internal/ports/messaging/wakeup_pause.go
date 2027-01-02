package messaging

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type WakeupPauseRepository interface {
	ReadWakeupPauseContext(ctx context.Context, threadID int64, wakeupNumber int, actorUserID int64, callerSessionID *int64) (WakeupPauseContext, error)
	PauseWakeup(ctx context.Context, threadID int64, number int, bySeat domain.SeatKey, now time.Time) (domain.Wakeup, error)
	ResumeWakeup(ctx context.Context, threadID int64, number int, now time.Time, loc *time.Location) (domain.Wakeup, *domain.MissedWakeupNotice, error)
}
