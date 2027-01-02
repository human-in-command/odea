package structures

import (
	"context"
	"log/slog"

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
	var request *domain.StructureChangeRecord
	var installed *domain.Crew
	var installedCaller domain.StructureCaller
	var installedVersion domain.StructureVersion
	if err := s.txMgr.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.structures.LockStructure(txCtx, editor.OwnerUserID, setup.StructureID); err != nil {
			return err
		}
		version, isHeldBack, err := s.versionToFollow(txCtx, editor.OwnerUserID, setup.StructureID, setup.Version)
		if err != nil {
			return err
		}
		asked := domain.StructureChangeRequest{Gesture: domain.CrewChangeInstall, Version: version, Mode: setup.Mode, IsHeldBack: isHeldBack}
		if asked.HasClosedDocument, err = s.hasClosedDocument(txCtx, actor, editor, version); err != nil {
			return err
		}
		if setup.RepositoryID != nil {
			already, err := s.locks.LockRepositoryCrews(txCtx, editor.OwnerUserID, *setup.RepositoryID)
			if err != nil {
				return err
			}
			asked.IsRepositoryTaken = already > 0
		}
		if refusal := editor.CheckCrewDocuments(version.Plan, setup.Documents); refusal != nil {
			return refusal
		}
		caller, err := s.callerOf(txCtx, editor)
		if err != nil {
			return err
		}
		if err := s.checkCrewDocuments(txCtx, editor, version, setup.Documents); err != nil {
			return err
		}
		installedCaller, installedVersion = caller, version
		change := crewChange{record: s.newChange(editor, domain.CrewChangeInstall, version, version.Number, setup.Reason), target: version, documents: setup.Documents}
		change.record.Setup = &domain.StructureChangeSetup{Name: setup.Name, RepositoryID: setup.RepositoryID, Mode: setup.Mode}
		change.onInstall = func(crew domain.Crew) { installed = &crew }
		request, err = s.submit(txCtx, editor, caller, caller.AskChange(asked), change, false)
		return err
	}); err != nil {
		return StructureView{}, err
	}
	var fill *domain.CrewFillResult
	if installed != nil && domain.ShouldAutoFillOnInstall(installedCaller, installedVersion) && s.fillSources != nil && s.launcher != nil {
		var fillErr error
		if fill, fillErr = s.fillCrewSeats(ctx, editor.OwnerUserID, installed.ID); fillErr != nil {
			slog.WarnContext(ctx, "auto-fill after crew install failed", slog.Int64("crew_id", installed.ID), slog.Any("error", fillErr))
		}
	}
	shown, err := s.tellAndView(ctx, editor, domain.StructureVersion{StructureID: setup.StructureID}, request)
	shown.Installed = installed
	shown.Fill = fill
	return shown, err
}

func (s *Service) versionToFollow(ctx context.Context, ownerUserID, structureID int64, number int) (domain.StructureVersion, bool, error) {
	record, err := s.activeStructure(ctx, ownerUserID, structureID)
	if err != nil {
		return domain.StructureVersion{}, false, err
	}
	version, err := s.versions.GetStructureVersion(ctx, ownerUserID, structureID, number)
	if err != nil {
		return domain.StructureVersion{}, false, err
	}
	if refusal := domain.CheckVersionToFollow(version, record); refusal != nil {
		return domain.StructureVersion{}, false, refusal
	}
	return version, record.IsHeldBack, nil
}

func (s *Service) callerOf(ctx context.Context, editor domain.StructureEditor) (domain.StructureCaller, error) {
	if editor.SessionID == nil {
		return domain.StructureCaller{IsOwner: true}, nil
	}
	return s.callers.GetStructureCaller(ctx, editor.OwnerUserID, *editor.SessionID)
}
