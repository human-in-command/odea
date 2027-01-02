package structures

import (
	"context"
	"slices"

	"odea/server/internal/domain"
)

func (s *Service) Replace(ctx context.Context, actor domain.Actor, crewID, structureID int64, number int, decision Decision) (StructureView, error) {
	return s.changeCrew(ctx, actor, crewID, structureID, decision, func(txCtx context.Context, held heldCrew) (*domain.StructureChangeRecord, error) {
		waiting, err := s.waiting.GetWaitingChange(txCtx, crewID)
		if err != nil {
			return nil, err
		}
		if refusal := domain.CheckReplacement(held.crew.Crew, structureID, waiting != nil); refusal != nil {
			return nil, refusal
		}
		next, _, err := s.versionToFollow(txCtx, held.editor.OwnerUserID, structureID, number)
		if err != nil {
			return nil, err
		}
		change := crewChange{
			record: s.newChange(held.editor, domain.CrewChangeReplace, next, 0, decision.Reason), target: next,
			moves: []domain.CrewMove{{Crew: held.crew, Before: held.version.Snapshot(), After: next.Snapshot(), IsReplacement: held.crew.StructureID != structureID}},
		}
		answer := held.caller.AskChange(domain.StructureChangeRequest{Gesture: domain.CrewChangeReplace})
		return s.submit(txCtx, held.editor, held.caller, answer, change, decision.IsAppliedNow)
	})
}

func (s *Service) Remove(ctx context.Context, actor domain.Actor, crewID int64, decision Decision) (StructureView, error) {
	return s.changeCrew(ctx, actor, crewID, 0, decision, func(txCtx context.Context, held heldCrew) (*domain.StructureChangeRecord, error) {
		change := crewChange{
			record:    s.newChange(held.editor, domain.CrewChangeRemove, held.version, 0, decision.Reason),
			moves:     []domain.CrewMove{{Crew: held.crew, Before: held.version.Snapshot(), IsRemoval: true}},
			onMissed:  held.onMissed,
			onResumed: held.onResumed,
		}
		answer := held.caller.AskChange(domain.StructureChangeRequest{Gesture: domain.CrewChangeRemove})
		return s.submit(txCtx, held.editor, held.caller, answer, change, decision.IsAppliedNow)
	})
}

func (s *Service) SwitchMode(ctx context.Context, actor domain.Actor, crewID int64, mode domain.CrewMode, reason string) (StructureView, error) {
	return s.changeCrew(ctx, actor, crewID, 0, Decision{Reason: reason}, func(txCtx context.Context, held heldCrew) (*domain.StructureChangeRecord, error) {
		if refusal := domain.CheckCrewModeChange(held.crew.Crew, mode); refusal != nil {
			return nil, refusal
		}
		followed := held.version.Snapshot()
		change := crewChange{
			record:    s.newChange(held.editor, domain.CrewChangeSwitchMode, held.version, 0, reason),
			target:    held.version,
			moves:     []domain.CrewMove{{Crew: held.crew, Before: followed, After: followed, Mode: mode}},
			onMissed:  held.onMissed,
			onResumed: held.onResumed,
		}
		answer := held.caller.AskChange(domain.StructureChangeRequest{Gesture: domain.CrewChangeSwitchMode})
		return s.submit(txCtx, held.editor, held.caller, answer, change, false)
	})
}

func (s *Service) changeCrew(ctx context.Context, actor domain.Actor, crewID, targetID int64, decision Decision,
	change func(context.Context, heldCrew) (*domain.StructureChangeRecord, error),
) (StructureView, error) {
	editor, refusal := domain.StructureEditorOf(actor)
	if refusal != nil {
		return StructureView{}, refusal
	}
	if refusal := domain.CheckStructureReason(decision.Reason); refusal != nil {
		return StructureView{}, refusal
	}
	shownID := targetID
	var request *domain.StructureChangeRecord
	var missed []domain.MissedWakeupNotice
	var resumed []resumedCrewNotice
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
		version, err := s.versions.GetStructureVersion(txCtx, editor.OwnerUserID, crew.StructureID, crew.Version)
		if err != nil {
			return err
		}
		request, err = change(txCtx, heldCrew{
			editor:    editor,
			caller:    caller,
			crew:      crew,
			version:   version,
			onMissed:  func(items []domain.MissedWakeupNotice) { missed = append(missed, items...) },
			onResumed: func(items []resumedCrewNotice) { resumed = append(resumed, items...) },
		})
		if err != nil {
			return err
		}
		waiting, err := s.waiting.GetWaitingChange(txCtx, crewID)
		if waiting != nil {
			shownID = crew.StructureID
		}
		return err
	}); err != nil {
		return StructureView{}, err
	}
	publishMissedWakeups(ctx, s.bus, s.clock, editor.OwnerUserID, missed)
	s.tellResumedCrews(ctx, resumed, s.clock.Now().UTC())
	return s.tellAndView(ctx, editor, domain.StructureVersion{StructureID: shownID}, request)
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
