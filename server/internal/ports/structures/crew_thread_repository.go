package structures

import (
	"context"

	"odea/server/internal/domain"
)

type CrewThreadRepository interface {
	RecordCrewThread(ctx context.Context, origin domain.CrewThreadOrigin) error
	FindCrewThread(ctx context.Context, threadID int64) (domain.CrewThreadOrigin, bool, error)
	ListOpenCrewThreads(ctx context.Context, crewID int64) ([]domain.CrewThreadOrigin, error)
}
