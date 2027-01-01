package structures

import (
	"context"
	"slices"

	"odea/server/internal/domain"
)

func (s *Service) List(ctx context.Context, actor domain.Actor, includesArchived bool) ([]domain.StructureRecord, error) {
	editor, refusal := domain.StructureEditorOf(actor)
	if refusal != nil {
		return nil, refusal
	}
	records, err := s.structures.ListStructures(ctx, editor.OwnerUserID)
	if err != nil || includesArchived {
		return records, err
	}
	return slices.DeleteFunc(records, func(record domain.StructureRecord) bool { return record.ArchivedAt != nil }), nil
}

func (s *Service) Read(ctx context.Context, actor domain.Actor, structureID int64) (StructureView, error) {
	return s.ReadVersion(ctx, actor, structureID, 0)
}

func (s *Service) ReadVersion(ctx context.Context, actor domain.Actor, structureID int64, number int) (StructureView, error) {
	editor, refusal := domain.StructureEditorOf(actor)
	if refusal != nil {
		return StructureView{}, refusal
	}
	return s.view(ctx, editor, structureID, number)
}

func (s *Service) History(ctx context.Context, actor domain.Actor, structureID int64) ([]domain.StructureHistoryEntry, error) {
	editor, refusal := domain.StructureEditorOf(actor)
	if refusal != nil {
		return nil, refusal
	}
	return s.versions.ListStructureHistory(ctx, editor.OwnerUserID, structureID)
}

func (s *Service) Changes(ctx context.Context, actor domain.Actor, structureID int64) ([]domain.StructureChangeRecord, error) {
	editor, refusal := domain.StructureEditorOf(actor)
	if refusal != nil {
		return nil, refusal
	}
	if _, err := s.structures.GetStructure(ctx, editor.OwnerUserID, structureID); err != nil {
		return nil, err
	}
	changes, err := s.changes.ListStructureChanges(ctx, editor.OwnerUserID, structureID)
	if err != nil || editor.SessionID == nil {
		return changes, err
	}
	seen, _, err := s.seenCrews(ctx, editor, structureID)
	if err != nil {
		return nil, err
	}
	for index, change := range changes {
		changes[index].Crews = slices.DeleteFunc(change.Crews, func(touched domain.StructureChangeCrew) bool {
			return !slices.ContainsFunc(seen, func(crew domain.CrewAtWork) bool { return crew.ID == touched.CrewID })
		})
		changes[index].HiddenCrews = len(change.Crews) - len(changes[index].Crews)
	}
	return changes, nil
}

func (s *Service) Compare(ctx context.Context, actor domain.Actor, former, next VersionRef) (domain.StructureComparison, error) {
	editor, refusal := domain.StructureEditorOf(actor)
	if refusal != nil {
		return domain.StructureComparison{}, refusal
	}
	before, err := s.versions.GetStructureVersion(ctx, editor.OwnerUserID, former.StructureID, former.Number)
	if err != nil {
		return domain.StructureComparison{}, err
	}
	after, err := s.versions.GetStructureVersion(ctx, editor.OwnerUserID, next.StructureID, next.Number)
	if err != nil {
		return domain.StructureComparison{}, err
	}
	return domain.CompareStructures(before.Snapshot(), after.Snapshot()), nil
}
