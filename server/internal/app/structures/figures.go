package structures

import (
	"context"

	"odea/server/internal/domain"
)

func (s *Service) Figures(ctx context.Context, actor domain.Actor, structureID int64, days int) (domain.StructureFigures, error) {
	editor, refusal := domain.StructureEditorOf(actor)
	if refusal != nil {
		return domain.StructureFigures{}, refusal
	}
	if refusal := domain.CheckFigureDays(days); refusal != nil {
		return domain.StructureFigures{}, refusal
	}
	record, err := s.structures.GetStructure(ctx, editor.OwnerUserID, structureID)
	if err != nil {
		return domain.StructureFigures{}, err
	}
	version, err := s.versions.GetStructureVersion(ctx, editor.OwnerUserID, structureID, record.LastVersion)
	if err != nil {
		return domain.StructureFigures{}, err
	}
	now := s.clock.Now().UTC()
	events, err := s.figures.ListFigureEvents(ctx, editor.OwnerUserID, structureID, now.Add(-2*domain.FigurePeriod(days)), now)
	if err != nil {
		return domain.StructureFigures{}, err
	}
	return domain.CountStructureFigures(version.Plan, events, days, now), nil
}
