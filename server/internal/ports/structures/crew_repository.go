package structures

import (
	"context"

	"odea/server/internal/domain"
)

type CrewRepository interface {
	CreateCrew(ctx context.Context, ownerUserID int64, crew domain.Crew) (int64, error)
	GetCrew(ctx context.Context, ownerUserID, crewID int64) (domain.Crew, error)
	GetCrewAtWork(ctx context.Context, ownerUserID, crewID int64) (domain.CrewAtWork, error)
	ListStructureCrews(ctx context.Context, ownerUserID, structureID int64) ([]domain.CrewAtWork, error)
	ListCrewsHeadingTo(ctx context.Context, ownerUserID, structureID int64) ([]domain.CrewAtWork, error)
	UpdateCrew(ctx context.Context, crew domain.Crew) error
}
