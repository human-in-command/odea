package structures

import (
	"context"

	"odea/server/internal/domain"
)

func (s *Service) Validate(ctx context.Context, actor domain.Actor, structureID int64, number, knownValidated int) (StructureView, error) {
	editor, refusal := domain.StructureEditorOf(actor)
	if refusal != nil {
		return StructureView{}, refusal
	}
	if refusal := editor.CheckMayValidate(); refusal != nil {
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
		if refusal := domain.CheckStructureValidation(version, record.LastValidated, knownValidated); refusal != nil {
			return refusal
		}
		return s.versions.ValidateStructureVersion(txCtx, editor.OwnerUserID, structureID, number, s.clock.Now())
	}); err != nil {
		return StructureView{}, err
	}
	return s.view(ctx, editor.OwnerUserID, structureID, number)
}
