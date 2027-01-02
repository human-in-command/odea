package content

import (
	"context"

	"odea/server/internal/domain"
)

type CrewPinRepository interface {
	ListCrewPins(ctx context.Context, threadID, sessionID int64) ([]domain.CrewPinReading, error)
}
