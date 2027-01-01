package messaging

import (
	"context"

	"odea/server/internal/domain"
)

type StructureOriginRepository interface {
	ListStructureOrigins(ctx context.Context, threadID, sessionID int64) ([]domain.StructureOriginReading, error)
	ListOriginAgreements(ctx context.Context, threadID, sessionID int64) ([]domain.OriginAgreement, error)
	GetThreadCrewAudience(ctx context.Context, threadID, sessionID int64) (*domain.CrewAudience, error)
	GetThreadCrew(ctx context.Context, threadID int64) (*domain.ThreadCrew, error)
}
