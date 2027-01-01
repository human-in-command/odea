package structures

import (
	"context"

	"odea/server/internal/domain"
)

type CrewLockRepository interface {
	LockStructureCrews(ctx context.Context, ownerUserID, structureID int64) ([]domain.CrewAtWork, error)
	LockRepositoryCrews(ctx context.Context, ownerUserID, repositoryID int64) (int, error)
	LockCrew(ctx context.Context, ownerUserID, crewID int64) (domain.CrewAtWork, error)
}
