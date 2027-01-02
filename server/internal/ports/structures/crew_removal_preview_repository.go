package structures

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type CrewRemovalPreviewRepository interface {
	ReadCrewRemovalFacts(ctx context.Context, ownerUserID, crewID, structureID int64, now time.Time) (domain.CrewRemovalFacts, error)
}
