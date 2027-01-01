package structures

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type CrewRepository interface {
	CreateCrew(ctx context.Context, ownerUserID int64, crew domain.Crew) (int64, error)
	GetCrew(ctx context.Context, ownerUserID, crewID int64) (domain.Crew, error)
	ListStructureCrews(ctx context.Context, ownerUserID, structureID int64) ([]domain.CrewAtWork, error)
	LockStructureCrews(ctx context.Context, ownerUserID, structureID int64) ([]domain.CrewAtWork, error)
	LockRepositoryCrews(ctx context.Context, ownerUserID, repositoryID int64) (int, error)
	LockCrew(ctx context.Context, ownerUserID, crewID int64) (domain.CrewAtWork, error)
	UpdateCrew(ctx context.Context, crew domain.Crew) error
	ListSeatSessions(ctx context.Context, crewID int64) (map[domain.SeatKey][]int64, error)
	EndOtherSeatHolds(ctx context.Context, crewID int64, kept []domain.SeatKey, now time.Time) error
}
