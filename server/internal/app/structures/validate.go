package structures

import (
	"context"

	"odea/server/internal/domain"
)

func (s *Service) Validate(ctx context.Context, actor domain.Actor, structureID int64, number, knownValidated int, decision Decision) (StructureView, error) {
	editor, refusal := domain.StructureEditorOf(actor)
	if refusal != nil {
		return StructureView{}, refusal
	}
	if refusal := domain.CheckStructureReason(decision.Reason); refusal != nil {
		return StructureView{}, refusal
	}
	var request *domain.StructureChangeRecord
	if err := s.txMgr.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.structures.LockStructure(txCtx, editor.OwnerUserID, structureID); err != nil {
			return err
		}
		record, err := s.structures.GetStructure(txCtx, editor.OwnerUserID, structureID)
		if err != nil {
			return err
		}
		version, err := s.versions.GetStructureVersion(txCtx, editor.OwnerUserID, structureID, number)
		if err != nil {
			return err
		}
		if refusal := domain.CheckStructureValidation(version, record.LastValidated, knownValidated); refusal != nil {
			return refusal
		}
		caller, err := s.callerOf(txCtx, editor)
		if err != nil {
			return err
		}
		crews, err := s.locks.LockStructureCrews(txCtx, editor.OwnerUserID, structureID)
		if err != nil {
			return err
		}
		change := crewChange{record: s.newChange(editor, domain.CrewChangeValidate, version, record.FollowedVersion(), decision.Reason), target: version}
		if change.moves, err = s.movesTo(txCtx, editor.OwnerUserID, crews, version); err != nil {
			return err
		}
		answer := caller.AskChange(domain.StructureChangeRequest{Gesture: domain.CrewChangeValidate})
		if answer.Verdict == domain.StructureVerdictAgreement {
			if err := s.checkAskedChanges(txCtx, editor.OwnerUserID, change, record.LastValidated); err != nil {
				return err
			}
		}
		request, err = s.submit(txCtx, editor, caller, answer, change, decision.IsAppliedNow)
		return err
	}); err != nil {
		return StructureView{}, err
	}
	return s.tellAndView(ctx, editor, domain.StructureVersion{StructureID: structureID, Number: number}, request)
}
