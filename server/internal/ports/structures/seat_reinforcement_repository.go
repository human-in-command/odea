package structures

import (
	"context"

	"odea/server/internal/domain"
)

type SeatReinforcementRepository interface {
	ListClaimedCallingRequests(ctx context.Context, crewID int64) (map[int64]bool, error)
	ReadReinforcementSources(ctx context.Context, ownerUserID, crewID int64, seat domain.SeatKey) (string, []domain.ReinforcementHolder, []domain.ReinforcementMachine, error)
	GetReinforcementAlert(ctx context.Context, crewID int64, seat domain.SeatKey) (*domain.ReinforcementAlert, error)
	SaveReinforcementAlert(ctx context.Context, alert domain.ReinforcementAlert) error
	ClearReinforcementAlert(ctx context.Context, crewID int64, seat domain.SeatKey) error
	RecordReinforcementObservation(ctx context.Context, observed domain.StructureObservation, lastRequestID int64) (bool, error)
}
