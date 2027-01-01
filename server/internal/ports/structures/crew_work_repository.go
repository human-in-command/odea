package structures

import (
	"context"

	"odea/server/internal/domain"
)

type CrewWorkRepository interface {
	ReadCrewWork(ctx context.Context, crewID int64, asked domain.AskedGesture) (domain.CrewWork, bool, error)
}
