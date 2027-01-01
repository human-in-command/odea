package structures

import (
	"context"
	"slices"

	"odea/server/internal/domain"
)

func (s *Service) Replace(ctx context.Context, actor domain.Actor, crewID, structureID int64, number int, decision Decision) (StructureView, error) {
	return s.changeCrew(ctx, actor, crewID, structureID, domain.CrewChangeReplace, decision, func(txCtx context.Context, editor domain.StructureEditor, crew domain.CrewAtWork, before domain.StructureVersion) error {
		if refusal := domain.CheckReplacement(crew.Crew, structureID); refusal != nil {
			return refusal
		}
		next, err := s.versionToFollow(txCtx, editor.OwnerUserID, structureID, number)
		if err != nil {
			return err
		}
		move := domain.CrewMove{Crew: crew, Before: before.Snapshot(), After: next.Snapshot(), IsReplacement: true}
		return s.move(txCtx, editor, []domain.CrewMove{move}, domain.CrewChangeReplace, next, decision)
	})
}

func (s *Service) Remove(ctx context.Context, actor domain.Actor, crewID int64, decision Decision) (StructureView, error) {
	return s.changeCrew(ctx, actor, crewID, 0, domain.CrewChangeRemove, decision, func(txCtx context.Context, editor domain.StructureEditor, crew domain.CrewAtWork, before domain.StructureVersion) error {
		move := domain.CrewMove{Crew: crew, Before: before.Snapshot()}
		return s.move(txCtx, editor, []domain.CrewMove{move}, domain.CrewChangeRemove, before, decision)
	})
}

func (s *Service) SwitchMode(ctx context.Context, actor domain.Actor, crewID int64, mode domain.CrewMode, reason string) (StructureView, error) {
	return s.changeCrew(ctx, actor, crewID, 0, domain.CrewChangeSwitchMode, Decision{Reason: reason}, func(txCtx context.Context, editor domain.StructureEditor, crew domain.CrewAtWork, before domain.StructureVersion) error {
		if refusal := domain.CheckCrewModeChange(crew.Crew, mode); refusal != nil {
			return refusal
		}
		next := crew.Crew
		next.Mode = mode
		if err := s.crews.UpdateCrew(txCtx, next); err != nil {
			return err
		}
		return s.record(txCtx, editor, domain.CrewChangeSwitchMode, before, reason, formerCrew(crew, mode))
	})
}

func (s *Service) changeCrew(ctx context.Context, actor domain.Actor, crewID, targetID int64, gesture domain.CrewChangeGesture, decision Decision,
	change func(context.Context, domain.StructureEditor, domain.CrewAtWork, domain.StructureVersion) error,
) (StructureView, error) {
	editor, refusal := domain.StructureEditorOf(actor)
	if refusal != nil {
		return StructureView{}, refusal
	}
	if refusal := domain.CheckStructureReason(decision.Reason); refusal != nil {
		return StructureView{}, refusal
	}
	shownID := targetID
	if err := s.txMgr.WithinTx(ctx, func(txCtx context.Context) error {
		crew, err := s.lockCrew(txCtx, editor.OwnerUserID, crewID, targetID)
		if err != nil {
			return err
		}
		if shownID == 0 {
			shownID = crew.StructureID
		}
		caller, err := s.callerOf(txCtx, editor)
		if err != nil {
			return err
		}
		if !caller.Sees(crew) {
			return domain.ErrNotFound
		}
		if refusal := caller.AskChange(domain.StructureChangeRequest{Gesture: gesture}).ChangeRefusal(); refusal != nil {
			return refusal
		}
		before, err := s.versions.GetStructureVersion(txCtx, editor.OwnerUserID, crew.StructureID, crew.Version)
		if err != nil {
			return err
		}
		return change(txCtx, editor, crew, before)
	}); err != nil {
		return StructureView{}, err
	}
	return s.view(ctx, editor, shownID, 0)
}

func (s *Service) lockCrew(ctx context.Context, ownerUserID, crewID, targetID int64) (domain.CrewAtWork, error) {
	crew, err := s.crews.GetCrew(ctx, ownerUserID, crewID)
	if err != nil {
		return domain.CrewAtWork{}, err
	}
	locked := []int64{crew.StructureID}
	if targetID != 0 && targetID != crew.StructureID {
		locked = append(locked, targetID)
	}
	slices.Sort(locked)
	for _, structureID := range locked {
		if err := s.structures.LockStructure(ctx, ownerUserID, structureID); err != nil {
			return domain.CrewAtWork{}, err
		}
	}
	current, err := s.locks.LockCrew(ctx, ownerUserID, crewID)
	if err == nil && current.StructureID != crew.StructureID {
		return domain.CrewAtWork{}, domain.CrewMovedMeanwhile()
	}
	return current, err
}
