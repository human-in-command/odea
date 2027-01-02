package structures

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type StandingThreadEntryRepository interface {
	EnterOwner(ctx context.Context, threadID, ownerUserID int64, now time.Time) error
	EnterStandingThread(ctx context.Context, threadID int64, seat domain.SeatKey, sessionIDs []int64, now time.Time) error
	SettleCrewWakes(ctx context.Context, crewID int64) error
}
