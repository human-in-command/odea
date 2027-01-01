package structures

import (
	"context"
	"maps"
	"slices"

	"odea/server/internal/domain"
)

type Draft struct {
	Name      string
	Purpose   string
	Plan      domain.StructurePlan
	Documents map[domain.PlanDocumentKey]int64
	Reason    string
}

func (draft Draft) snapshot() domain.StructureSnapshot {
	return domain.StructureSnapshot{
		Structure: domain.Structure{Name: draft.Name, Purpose: draft.Purpose, Plan: draft.Plan},
		Documents: draft.Documents,
	}
}

func (draft Draft) check() *domain.Refusal {
	if refusal := domain.CheckStructureDraft(draft.snapshot().Structure); refusal != nil {
		return refusal
	}
	if refusal := domain.CheckDefaultDocuments(draft.Plan, draft.Documents); refusal != nil {
		return refusal
	}
	return domain.CheckStructureReason(draft.Reason)
}

func (s *Service) newVersion(editor domain.StructureEditor, structureID int64, draft Draft) domain.StructureVersion {
	return domain.StructureVersion{
		StructureID: structureID, Name: draft.Name, Purpose: draft.Purpose, Plan: draft.Plan, Documents: draft.Documents,
		Reason: draft.Reason, AuthorSessionID: editor.SessionID, CreatedAt: s.clock.Now(),
	}
}

func (s *Service) checkDocuments(ctx context.Context, ownerUserID int64, documents map[domain.PlanDocumentKey]int64) error {
	titles, err := s.documents.ReadableDocumentTitles(ctx, ownerUserID, slices.Collect(maps.Values(documents)))
	if err != nil {
		return err
	}
	if refusal := domain.CheckReadableDocuments(documents, titles); refusal != nil {
		return refusal
	}
	return nil
}

func (s *Service) Create(ctx context.Context, actor domain.Actor, draft Draft, layout domain.StructureLayout) (StructureView, error) {
	editor, refusal := domain.StructureEditorOf(actor)
	if refusal != nil {
		return StructureView{}, refusal
	}
	return s.create(ctx, editor, draft, layout)
}

func (s *Service) create(ctx context.Context, editor domain.StructureEditor, draft Draft, layout domain.StructureLayout) (StructureView, error) {
	if refusal := draft.check(); refusal != nil {
		return StructureView{}, refusal
	}
	if err := layout.Check(); err != nil {
		return StructureView{}, err
	}
	if err := s.checkDocuments(ctx, editor.OwnerUserID, draft.Documents); err != nil {
		return StructureView{}, err
	}
	record := domain.StructureRecord{OwnerUserID: editor.OwnerUserID, Layout: layout, CreatedAt: s.clock.Now()}
	first := s.newVersion(editor, 0, draft)
	structureID, err := s.structures.CreateStructure(ctx, record, first)
	if err != nil {
		return StructureView{}, err
	}
	first.StructureID, first.Number = structureID, 1
	return s.tellAndView(ctx, editor, first, nil)
}

func (s *Service) Duplicate(ctx context.Context, actor domain.Actor, structureID int64, name string) (StructureView, error) {
	editor, refusal := domain.StructureEditorOf(actor)
	if refusal != nil {
		return StructureView{}, refusal
	}
	model, err := s.view(ctx, editor, structureID, 0)
	if err != nil {
		return StructureView{}, err
	}
	copied := Draft{Name: name, Purpose: model.Version.Purpose, Plan: model.Version.Plan}
	return s.create(ctx, editor, copied, model.Record.Layout.Within(model.Version.Plan))
}

func (s *Service) Save(ctx context.Context, actor domain.Actor, structureID int64, baseVersion int, draft Draft, isNow bool) (StructureView, error) {
	editor, refusal := domain.StructureEditorOf(actor)
	if refusal != nil {
		return StructureView{}, refusal
	}
	if refusal := draft.check(); refusal != nil {
		return StructureView{}, refusal
	}
	next := s.newVersion(editor, structureID, draft)
	var request *domain.StructureChangeRecord
	if err := s.txMgr.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.structures.LockStructure(txCtx, editor.OwnerUserID, structureID); err != nil {
			return err
		}
		record, err := s.activeStructure(txCtx, editor.OwnerUserID, structureID)
		if err != nil {
			return err
		}
		former, err := s.versions.GetStructureVersion(txCtx, editor.OwnerUserID, structureID, record.LastVersion)
		if err != nil {
			return err
		}
		if refusal := domain.CheckStructureSave(former.Snapshot(), draft.snapshot(), record.LastVersion, baseVersion); refusal != nil {
			return refusal
		}
		if err := s.checkDocuments(txCtx, editor.OwnerUserID, draft.Documents); err != nil {
			return err
		}
		crews, err := s.crewsOnDraft(txCtx, editor.OwnerUserID, record, draft)
		if err != nil {
			return err
		}
		if next.Number, err = s.versions.AddStructureVersion(txCtx, editor.OwnerUserID, next); err != nil {
			return err
		}
		change := crewChange{record: s.newChange(editor, domain.CrewChangeEditDraft, next, record.FollowedVersion(), draft.Reason), target: next}
		if len(crews) == 0 {
			return s.closeOutdated(txCtx, editor.OwnerUserID, change)
		}
		request, err = s.editDraft(txCtx, editor, crews, change, isNow)
		return err
	}); err != nil {
		return StructureView{}, err
	}
	return s.tellAndView(ctx, editor, next, request)
}

func (s *Service) editDraft(ctx context.Context, editor domain.StructureEditor, crews []domain.CrewAtWork, change crewChange, isNow bool) (*domain.StructureChangeRecord, error) {
	caller, err := s.callerOf(ctx, editor)
	if err != nil {
		return nil, err
	}
	if change.moves, err = s.movesTo(ctx, editor.OwnerUserID, crews, change.target); err != nil {
		return nil, err
	}
	var answer domain.StructureAnswer
	for _, move := range change.moves {
		if answer, err = s.askEdit(ctx, editor.OwnerUserID, caller, move); err != nil {
			return nil, err
		}
		if answer.Verdict != domain.StructureVerdictYes {
			break
		}
	}
	if answer.Verdict == domain.StructureVerdictAgreement {
		if err := s.checkAskedChanges(ctx, editor.OwnerUserID, change, 0); err != nil {
			return nil, err
		}
	}
	return s.submit(ctx, editor, caller, answer, change, isNow)
}

func (s *Service) askEdit(ctx context.Context, ownerUserID int64, caller domain.StructureCaller, move domain.CrewMove) (domain.StructureAnswer, error) {
	former, err := s.versions.GetStructureVersion(ctx, ownerUserID, move.Crew.StructureID, move.Crew.Version)
	if err != nil {
		return domain.StructureAnswer{}, err
	}
	answer := caller.AskChange(domain.StructureChangeRequest{
		Gesture: domain.CrewChangeEditDraft, Version: former, Effect: domain.CompareStructures(move.Before, move.After).Effect,
	})
	if answer.Verdict != domain.StructureVerdictYes {
		return answer, nil
	}
	waiting, err := s.waiting.GetWaitingChange(ctx, move.Crew.ID)
	if err != nil || waiting == nil {
		return answer, err
	}
	awaited, err := s.versions.GetStructureVersion(ctx, ownerUserID, waiting.StructureID, waiting.Version)
	if err != nil {
		return answer, err
	}
	return caller.AskOverWaiting(*waiting, awaited, move.After), nil
}

func (s *Service) SaveLayout(ctx context.Context, actor domain.Actor, structureID int64, layout domain.StructureLayout) error {
	editor, refusal := domain.StructureEditorOf(actor)
	if refusal != nil {
		return refusal
	}
	if err := layout.Check(); err != nil {
		return err
	}
	return s.txMgr.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.structures.LockStructure(txCtx, editor.OwnerUserID, structureID); err != nil {
			return err
		}
		if _, err := s.activeStructure(txCtx, editor.OwnerUserID, structureID); err != nil {
			return err
		}
		return s.structures.SaveStructureLayout(txCtx, editor.OwnerUserID, structureID, layout)
	})
}

func (s *Service) crewsOnDraft(ctx context.Context, ownerUserID int64, record domain.StructureRecord, draft Draft) ([]domain.CrewAtWork, error) {
	if record.LastValidated > 0 {
		return nil, nil
	}
	crews, err := s.locks.LockStructureCrews(ctx, ownerUserID, record.ID)
	if err != nil || len(crews) == 0 {
		return nil, err
	}
	if refusal := domain.ValidateStructure(draft.snapshot().Structure); refusal != nil {
		return nil, refusal
	}
	return crews, nil
}
