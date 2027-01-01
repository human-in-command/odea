package structures

import (
	"context"

	"odea/server/internal/domain"
)

func (s *Service) NameDocuments(ctx context.Context, actor domain.Actor, crewID int64, documents map[domain.PlanDocumentKey]int64) (StructureView, error) {
	editor, refusal := domain.StructureEditorOf(actor)
	if refusal != nil {
		return StructureView{}, refusal
	}
	var structureID int64
	if err := s.txMgr.WithinTx(ctx, func(txCtx context.Context) error {
		crew, err := s.lockCrew(txCtx, editor.OwnerUserID, crewID, 0)
		if err != nil {
			return err
		}
		caller, err := s.callerOf(txCtx, editor)
		if err != nil {
			return err
		}
		if !caller.Sees(crew) {
			return domain.ErrNotFound
		}
		if refusal := editor.RefuseNamingDocuments(); refusal != nil {
			return refusal
		}
		structureID = crew.StructureID
		version, err := s.versions.GetStructureVersion(txCtx, editor.OwnerUserID, crew.StructureID, crew.Version)
		if err != nil {
			return err
		}
		if err := s.saveDocuments(txCtx, editor, crew.ID, version, documents); err != nil {
			return err
		}
		return s.settleStandingThreads(txCtx, editor.OwnerUserID, crew.Crew, version.Plan, version)
	}); err != nil {
		return StructureView{}, err
	}
	return s.view(ctx, editor, structureID, 0)
}

func (s *Service) saveDocuments(ctx context.Context, editor domain.StructureEditor, crewID int64, version domain.StructureVersion,
	documents map[domain.PlanDocumentKey]int64,
) error {
	if refusal := editor.CheckCrewDocuments(version.Plan, documents); refusal != nil {
		return refusal
	}
	if err := s.checkDocuments(ctx, editor.OwnerUserID, documents); err != nil {
		return err
	}
	return s.crewDocuments.SaveCrewDocuments(ctx, crewID, documents)
}
