package structures

import (
	"context"

	"odea/server/internal/domain"
)

type SeatWakeRepository interface {
	ClaimSeatWakes(ctx context.Context) ([]domain.SeatWake, error)
}

type SleeperWaker interface {
	WakeHibernatedLineOfSession(ctx context.Context, threadID, sessionID int64) (int, error)
}
