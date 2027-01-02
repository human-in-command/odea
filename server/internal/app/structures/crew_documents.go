package structures

import (
	"context"
	"maps"
	"slices"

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
		if err := s.checkCrewDocuments(txCtx, editor, version, documents); err != nil {
			return err
		}
		if err := s.crewDocuments.SaveCrewDocuments(txCtx, crew.ID, documents); err != nil {
			return err
		}
		return s.settleStandingThreads(txCtx, editor.OwnerUserID, crew.Crew, version.Plan, version)
	}); err != nil {
		return StructureView{}, err
	}
	return s.view(ctx, editor, structureID, 0)
}

func (s *Service) checkCrewDocuments(ctx context.Context, editor domain.StructureEditor, version domain.StructureVersion, documents map[domain.PlanDocumentKey]int64) error {
	if refusal := editor.CheckCrewDocuments(version.Plan, documents); refusal != nil {
		return refusal
	}
	return s.checkDocuments(ctx, editor.OwnerUserID, documents)
}

func (s *Service) loadCrewDocuments(ctx context.Context, crews []domain.CrewAtWork) ([]int64, error) {
	var documentIDs []int64
	for index := range crews {
		named, err := s.crewDocuments.ListCrewDocuments(ctx, crews[index].ID)
		if err != nil {
			return nil, err
		}
		crews[index].Documents = named
		documentIDs = slices.AppendSeq(documentIDs, maps.Values(named))
	}
	return documentIDs, nil
}
