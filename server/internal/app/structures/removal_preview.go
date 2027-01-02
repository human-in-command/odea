package structures

import (
	"context"

	"odea/server/internal/domain"
)

func (s *Service) RemovalPreview(ctx context.Context, actor domain.Actor, crewID int64) (domain.CrewRemovalPreview, error) {
	if refusal := domain.CheckSeatFilledByOwner(actor); refusal != nil {
		return domain.CrewRemovalPreview{}, refusal
	}
	crew, err := s.crews.GetCrewAtWork(ctx, actor.UserID, crewID)
	if err != nil {
		return domain.CrewRemovalPreview{}, err
	}
	version, err := s.versions.GetStructureVersion(ctx, actor.UserID, crew.StructureID, crew.Version)
	if err != nil {
		return domain.CrewRemovalPreview{}, err
	}
	return s.buildRemovalPreview(ctx, actor.UserID, crew, version)
}

func (s *Service) buildRemovalPreview(ctx context.Context, ownerUserID int64, crew domain.CrewAtWork, version domain.StructureVersion) (domain.CrewRemovalPreview, error) {
	now := s.clock.Now().UTC()
	var facts domain.CrewRemovalFacts
	if s.removalPreview != nil {
		var err error
		facts, err = s.removalPreview.ReadCrewRemovalFacts(ctx, ownerUserID, crew.ID, crew.StructureID, now)
		if err != nil {
			return domain.CrewRemovalPreview{}, err
		}
	}
	return domain.BuildCrewRemovalPreview(crew.Crew, version.Name, version.Plan, facts, now), nil
}
