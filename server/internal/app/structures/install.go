package structures

import (
	"context"

	"odea/server/internal/domain"
)

func (s *Service) Install(ctx context.Context, actor domain.Actor, setup CrewSetup) (StructureView, error) {
	editor, refusal := domain.StructureEditorOf(actor)
	if refusal != nil {
		return StructureView{}, refusal
	}
	if refusal := domain.CheckCrew(setup.Name, setup.Mode); refusal != nil {
		return StructureView{}, refusal
	}
	if refusal := domain.CheckStructureReason(setup.Reason); refusal != nil {
		return StructureView{}, refusal
	}
	if err := s.txMgr.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.structures.LockStructure(txCtx, editor.OwnerUserID, setup.StructureID); err != nil {
			return err
		}
		version, err := s.versionToFollow(txCtx, editor.OwnerUserID, setup.StructureID, setup.Version)
		if err != nil {
			return err
		}
		request := domain.StructureChangeRequest{Gesture: domain.CrewChangeInstall, Version: version, Mode: setup.Mode}
		if setup.RepositoryID != nil {
			already, err := s.locks.LockRepositoryCrews(txCtx, editor.OwnerUserID, *setup.RepositoryID)
			if err != nil {
				return err
			}
			request.IsRepositoryTaken = already > 0
		}
		if _, err := s.allow(txCtx, editor, request); err != nil {
			return err
		}
		crew := domain.Crew{
			StructureID: setup.StructureID, Version: setup.Version, RepositoryID: setup.RepositoryID,
			Name: setup.Name, Mode: setup.Mode, CreatedAt: s.clock.Now(),
		}
		if crew.ID, err = s.crews.CreateCrew(txCtx, editor.OwnerUserID, crew); err != nil {
			return err
		}
		if err := s.saveDocuments(txCtx, editor, crew.ID, version, setup.Documents); err != nil {
			return err
		}
		if err := s.settleStandingThreads(txCtx, editor.OwnerUserID, crew, domain.StructurePlan{}, version); err != nil {
			return err
		}
		installed := domain.StructureChangeCrew{CrewID: crew.ID, Mode: crew.Mode}
		return s.record(txCtx, editor, domain.CrewChangeInstall, version, setup.Reason, installed)
	}); err != nil {
		return StructureView{}, err
	}
	return s.view(ctx, editor, setup.StructureID, 0)
}

func (s *Service) versionToFollow(ctx context.Context, ownerUserID, structureID int64, number int) (domain.StructureVersion, error) {
	record, err := s.structures.GetStructure(ctx, ownerUserID, structureID)
	if err != nil {
		return domain.StructureVersion{}, err
	}
	version, err := s.versions.GetStructureVersion(ctx, ownerUserID, structureID, number)
	if err != nil {
		return domain.StructureVersion{}, err
	}
	if refusal := domain.CheckVersionToFollow(version, record); refusal != nil {
		return domain.StructureVersion{}, refusal
	}
	return version, nil
}

func (s *Service) callerOf(ctx context.Context, editor domain.StructureEditor) (domain.StructureCaller, error) {
	if editor.SessionID == nil {
		return domain.StructureCaller{IsOwner: true}, nil
	}
	return s.callers.GetStructureCaller(ctx, editor.OwnerUserID, *editor.SessionID)
}

func (s *Service) allow(ctx context.Context, editor domain.StructureEditor, request domain.StructureChangeRequest) (domain.StructureCaller, error) {
	caller, err := s.callerOf(ctx, editor)
	if err != nil {
		return caller, err
	}
	if refusal := caller.AskChange(request).ChangeRefusal(); refusal != nil {
		return caller, refusal
	}
	return caller, nil
}

func (s *Service) record(ctx context.Context, editor domain.StructureEditor, gesture domain.CrewChangeGesture,
	version domain.StructureVersion, reason string, touched ...domain.StructureChangeCrew,
) error {
	return s.changes.RecordStructureChange(ctx, editor.OwnerUserID, domain.StructureChangeRecord{
		StructureID: version.StructureID, Version: version.Number, Gesture: gesture,
		AuthorSessionID: editor.SessionID, Reason: reason, CreatedAt: s.clock.Now(), Crews: touched,
	})
}
