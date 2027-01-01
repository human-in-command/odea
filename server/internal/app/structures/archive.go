package structures

import (
	"context"
	"slices"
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
	var request *domain.StructureChangeRecord
	if err := s.txMgr.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.structures.LockStructure(txCtx, editor.OwnerUserID, structureID); err != nil {
			return err
		}
		record, err := s.structures.GetStructure(txCtx, editor.OwnerUserID, structureID)
		if err != nil {
			return err
		}
		caller, err := s.callerOf(txCtx, editor)
		if err != nil {
			return err
		}
		answer := caller.AskChange(domain.StructureChangeRequest{Gesture: gesture})
		if refusal := answer.ChangeRefusal(); gesture == domain.CrewChangeRestore && refusal != nil {
			return refusal
		}
		archivedAt, err := s.checkShelving(txCtx, caller, record, gesture, reason)
		if err != nil {
			return err
		}
		target := domain.StructureVersion{StructureID: structureID, Number: record.LastVersion}
		change := crewChange{record: s.newChange(editor, gesture, target, 0, reason), target: target}
		if gesture == domain.CrewChangeArchive {
			request, err = s.submit(txCtx, editor, caller, answer, change, false)
			return err
		}
		if err := s.structures.SetStructureArchived(txCtx, editor.OwnerUserID, structureID, archivedAt); err != nil {
			return err
		}
		if _, err := s.changes.RecordStructureChange(txCtx, editor.OwnerUserID, change.record); err != nil {
			return err
		}
		return s.closeOutdated(txCtx, editor.OwnerUserID, change)
	}); err != nil {
		return StructureView{}, err
	}
	return s.tellAndView(ctx, editor, domain.StructureVersion{StructureID: structureID}, request)
}

func (s *Service) checkShelving(ctx context.Context, caller domain.StructureCaller, record domain.StructureRecord, gesture domain.CrewChangeGesture,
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
	followers, err := s.crews.ListStructureCrews(ctx, record.OwnerUserID, record.ID)
	if err != nil {
		return nil, err
	}
	crews = append(crews, slices.DeleteFunc(followers, func(follower domain.CrewAtWork) bool {
		return slices.ContainsFunc(crews, func(crew domain.CrewAtWork) bool { return crew.ID == follower.ID })
	})...)
	if refusal := caller.CheckStructureArchive(record, crews, reason); refusal != nil {
		return nil, refusal
	}
	now := s.clock.Now()
	return &now, nil
}

func (s *Service) archive(ctx context.Context, ownerUserID int64, change domain.StructureChangeRecord) error {
	record, err := s.structures.GetStructure(ctx, ownerUserID, change.StructureID)
	if err != nil {
		return err
	}
	archivedAt, err := s.checkShelving(ctx, domain.StructureCaller{IsOwner: true}, record, domain.CrewChangeArchive, change.Reason)
	if err != nil {
		return err
	}
	return s.structures.SetStructureArchived(ctx, ownerUserID, change.StructureID, archivedAt)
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
