package structures

import (
	"context"

	"odea/server/internal/domain"
)

type CrewFillSourceRepository interface {
	ReadReinforcementSources(ctx context.Context, ownerUserID, crewID int64, seat domain.SeatKey) (string, []domain.ReinforcementHolder, []domain.ReinforcementMachine, error)
}
