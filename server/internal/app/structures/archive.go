package structures

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

func (s *Service) Archive(ctx context.Context, actor domain.Actor, structureID int64, reason string) (StructureView, error) {
	return s.shelve(ctx, actor, structureID, domain.CrewChangeArchive, reason)
}

func (s *Service) Restore(ctx context.Context, actor domain.Actor, structureID int64, reason string) (StructureView, error) {
	return s.shelve(ctx, actor, structureID, domain.CrewChangeRestore, reason)
}

func (s *Service) shelve(ctx context.Context, actor domain.Actor, structureID int64, gesture domain.CrewChangeGesture, reason string) (StructureView, error) {
	editor, refusal := domain.StructureEditorOf(actor)
	if refusal != nil {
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
		if _, err := s.allow(txCtx, editor, domain.StructureChangeRequest{Gesture: gesture}); err != nil {
			return err
		}
		archivedAt, err := s.checkShelving(txCtx, record, gesture, reason)
		if err != nil {
			return err
		}
		if err := s.structures.SetStructureArchived(txCtx, editor.OwnerUserID, structureID, archivedAt); err != nil {
			return err
		}
		version := domain.StructureVersion{StructureID: structureID, Number: record.LastVersion}
		return s.record(txCtx, editor, gesture, version, reason)
	}); err != nil {
		return StructureView{}, err
	}
	return s.view(ctx, editor, structureID, 0)
}

func (s *Service) checkShelving(ctx context.Context, record domain.StructureRecord, gesture domain.CrewChangeGesture,
	reason string,
) (*time.Time, error) {
	if gesture == domain.CrewChangeRestore {
		if refusal := domain.CheckStructureRestore(record, reason); refusal != nil {
			return nil, refusal
		}
		return nil, nil
	}
	crews, err := s.locks.LockStructureCrews(ctx, record.OwnerUserID, record.ID)
	if err != nil {
		return nil, err
	}
	if refusal := domain.CheckStructureArchive(record, crews, reason); refusal != nil {
		return nil, refusal
	}
	now := s.clock.Now()
	return &now, nil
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
