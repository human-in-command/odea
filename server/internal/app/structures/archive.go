package structures

import (
	"context"

	"odea/server/internal/domain"
)

func (s *Service) Archive(ctx context.Context, actor domain.Actor, structureID int64, reason string) (StructureView, error) {
	return s.shelve(ctx, actor, structureID, reason, func(txCtx context.Context, editor domain.StructureEditor,
		record domain.StructureRecord,
	) (*domain.StructureChangeRecord, error) {
		caller, err := s.callerOf(txCtx, editor)
		if err != nil {
			return nil, err
		}
		if err := s.checkArchive(txCtx, editor.OwnerUserID, caller, structureID, reason); err != nil {
			return nil, err
		}
		target := domain.StructureVersion{StructureID: structureID, Number: record.LastVersion}
		change := crewChange{record: s.newChange(editor, domain.CrewChangeArchive, target, 0, reason), target: target}
		answer := caller.AskChange(domain.StructureChangeRequest{Gesture: domain.CrewChangeArchive})
		return s.submit(txCtx, editor, caller, answer, change, false)
	})
}

func (s *Service) Restore(ctx context.Context, actor domain.Actor, structureID int64, reason string) (StructureView, error) {
	return s.shelve(ctx, actor, structureID, reason, func(txCtx context.Context, editor domain.StructureEditor,
		record domain.StructureRecord,
	) (*domain.StructureChangeRecord, error) {
		caller, err := s.callerOf(txCtx, editor)
		if err != nil {
			return nil, err
		}
		if refusal := caller.AskChange(domain.StructureChangeRequest{Gesture: domain.CrewChangeRestore}).ChangeRefusal(); refusal != nil {
			return nil, refusal
		}
		if refusal := domain.CheckStructureRestore(record, reason); refusal != nil {
			return nil, refusal
		}
		if err := s.structures.SetStructureArchived(txCtx, editor.OwnerUserID, structureID, nil); err != nil {
			return nil, err
		}
		target := domain.StructureVersion{StructureID: structureID, Number: record.LastVersion}
		_, err = s.changes.RecordStructureChange(txCtx, editor.OwnerUserID,
			s.newChange(editor, domain.CrewChangeRestore, target, 0, reason))
		return nil, err
	})
}

func (s *Service) shelve(ctx context.Context, actor domain.Actor, structureID int64, reason string,
	change func(context.Context, domain.StructureEditor, domain.StructureRecord) (*domain.StructureChangeRecord, error),
) (StructureView, error) {
	editor, refusal := domain.StructureEditorOf(actor)
	if refusal != nil {
		return StructureView{}, refusal
	}
	if refusal := domain.CheckStructureReason(reason); refusal != nil {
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
		request, err = change(txCtx, editor, record)
		return err
	}); err != nil {
		return StructureView{}, err
	}
	return s.tellAndView(ctx, editor, structureID, 0, request)
}

func (s *Service) checkArchive(ctx context.Context, ownerUserID int64, caller domain.StructureCaller, structureID int64,
	reason string,
) error {
	record, err := s.structures.GetStructure(ctx, ownerUserID, structureID)
	if err != nil {
		return err
	}
	crews, err := s.locks.LockStructureCrews(ctx, ownerUserID, structureID)
	if err != nil {
		return err
	}
	if refusal := caller.CheckStructureArchive(record, crews, reason); refusal != nil {
		return refusal
	}
	return nil
}

func (s *Service) archive(ctx context.Context, ownerUserID int64, caller domain.StructureCaller,
	change domain.StructureChangeRecord,
) error {
	if err := s.checkArchive(ctx, ownerUserID, caller, change.StructureID, change.Reason); err != nil {
		return err
	}
	now := s.clock.Now()
	return s.structures.SetStructureArchived(ctx, ownerUserID, change.StructureID, &now)
}

func (s *Service) activeStructure(ctx context.Context, ownerUserID, structureID int64) (domain.StructureRecord, error) {
	record, err := s.structures.GetStructure(ctx, ownerUserID, structureID)
	if err != nil {
		return domain.StructureRecord{}, err
	}
	if refusal := domain.CheckStructureActive(record); refusal != nil {
		return domain.StructureRecord{}, refusal
	}
	return record, nil
}
