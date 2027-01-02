package structures

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type WaitingChangeRepository interface {
	GetWaitingChange(ctx context.Context, crewID int64) (*domain.WaitingCrewChange, error)
	ListWaitingChanges(ctx context.Context) ([]domain.WaitingCrewChange, error)
	SettleCrewChange(ctx context.Context, changeID, crewID int64, state domain.CrewChangeState, now time.Time) error
	CancelWaitingRemoval(ctx context.Context, changeID, crewID int64, now time.Time) error
	SaveReadiness(ctx context.Context, changeID, crewID int64, asked []domain.SeatReadiness) error
}
