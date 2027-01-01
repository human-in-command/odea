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
		if _, err := s.allow(txCtx, editor, domain.StructureChangeRequest{Gesture: domain.CrewChangeValidate}); err != nil {
			return err
		}
		if refusal := domain.CheckStructureValidation(version, record.LastValidated, knownValidated); refusal != nil {
			return refusal
		}
		if err := s.versions.ValidateStructureVersion(txCtx, editor.OwnerUserID, structureID, number, s.clock.Now()); err != nil {
			return err
		}
		crews, err := s.crews.LockStructureCrews(txCtx, editor.OwnerUserID, structureID)
		if err != nil {
			return err
		}
		return s.follow(txCtx, editor, crews, domain.CrewChangeValidate, version, decision)
	}); err != nil {
		return StructureView{}, err
	}
	return s.view(ctx, editor, structureID, number)
}
