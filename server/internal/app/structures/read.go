package structures

import (
	"context"

	"odea/server/internal/domain"
)

func (s *Service) List(ctx context.Context, actor domain.Actor) ([]domain.StructureRecord, error) {
	editor, refusal := domain.StructureEditorOf(actor)
	if refusal != nil {
		return nil, refusal
	}
	return s.structures.ListStructures(ctx, editor.OwnerUserID)
}

func (s *Service) Read(ctx context.Context, actor domain.Actor, structureID int64) (StructureView, error) {
	return s.ReadVersion(ctx, actor, structureID, 0)
}

func (s *Service) ReadVersion(ctx context.Context, actor domain.Actor, structureID int64, number int) (StructureView, error) {
	editor, refusal := domain.StructureEditorOf(actor)
	if refusal != nil {
		return StructureView{}, refusal
	}
	return s.view(ctx, editor.OwnerUserID, structureID, number)
}

func (s *Service) History(ctx context.Context, actor domain.Actor, structureID int64) ([]domain.StructureHistoryEntry, error) {
	editor, refusal := domain.StructureEditorOf(actor)
	if refusal != nil {
		return nil, refusal
	}
	return s.versions.ListStructureHistory(ctx, editor.OwnerUserID, structureID)
}
