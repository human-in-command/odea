package structures

import (
	"context"

	"odea/server/internal/domain"
)

type ReadyWaitRepository interface {
	ListReadyWaits(ctx context.Context, changeID, crewID int64) ([]domain.ReadyWait, error)
	SaveReadyWait(ctx context.Context, changeID, crewID int64, wait domain.ReadyWait) error
	ListSeatPauses(ctx context.Context, crewID int64) (map[int64]domain.OwnerPause, error)
}
