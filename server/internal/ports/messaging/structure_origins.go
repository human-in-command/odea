package messaging

import (
	"context"

	"odea/server/internal/domain"
)

type StructureOriginRepository interface {
	ListStructureOrigins(ctx context.Context, threadID, sessionID int64) ([]domain.StructureOriginReading, error)
	GetThreadCrew(ctx context.Context, threadID, sessionID int64) (*domain.ThreadCrewReading, error)
}
