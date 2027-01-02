package structures

import (
	"context"
	"slices"

	"odea/server/internal/domain"
)

func (s *Service) ApplyWaiting(ctx context.Context, actor domain.Actor, crewID int64) (StructureView, error) {
	editor, refusal := domain.StructureEditorOf(actor)
	if refusal != nil {
		return StructureView{}, refusal
	}
	if refusal := (domain.StructureCaller{IsOwner: editor.SessionID == nil}).CheckApplyNow(true); refusal != nil {
		return StructureView{}, refusal
	}
	var shownID int64
	var missed []domain.MissedWakeupNotice
	if err := s.txMgr.WithinTx(ctx, func(txCtx context.Context) error {
		held, err := s.lockWait(txCtx, editor.OwnerUserID, crewID)
		if err != nil {
			return err
		}
		shownID = held.target.StructureID
		missed, err = s.finish(txCtx, editor.OwnerUserID, *held)
		return err
	}); err != nil {
		return StructureView{}, err
	}
	publishMissedWakeups(ctx, s.bus, s.clock, editor.OwnerUserID, missed)
	return s.tellAndView(ctx, editor, domain.StructureVersion{StructureID: shownID}, nil)
}

func (s *Service) ReadyForAgent(ctx context.Context, actor domain.Actor, crewID int64, seat domain.SeatKey, isConfirmed bool) (domain.StructureSheet, error) {
	return s.changeForAgent(ctx, actor, func(editor domain.StructureEditor) (StructureView, error) {
		var shownID int64
		var missed []domain.MissedWakeupNotice
		if err := s.txMgr.WithinTx(ctx, func(txCtx context.Context) error {
			var err error
			shownID, missed, err = s.sayReady(txCtx, actor, editor, crewID, seat, isConfirmed)
			return err
		}); err != nil {
			return StructureView{}, err
		}
		publishMissedWakeups(ctx, s.bus, s.clock, editor.OwnerUserID, missed)
		return s.tellAndView(ctx, editor, domain.StructureVersion{StructureID: shownID}, nil)
	})
}

func (s *Service) sayReady(ctx context.Context, actor domain.Actor, editor domain.StructureEditor, crewID int64, seat domain.SeatKey, isConfirmed bool) (int64, []domain.MissedWakeupNotice, error) {
	caller, err := s.callerOf(ctx, editor)
	if err != nil {
		return 0, nil, err
	}
	crew, err := s.crews.GetCrewAtWork(ctx, editor.OwnerUserID, crewID)
	if err != nil {
		return 0, nil, err
	}
	if !caller.Sees(crew) {
		return 0, nil, domain.ErrNotFound
	}
	held, err := s.lockWait(ctx, editor.OwnerUserID, crewID)
	if err != nil {
		return 0, nil, err
	}
	wait := held.wait
	if refusal := wait.IsOfCaller(caller); refusal != nil {
		return 0, nil, refusal
	}
	if seat == "" {
		seat = caller.Seat
	}
	if refusal := wait.CheckReady(caller, seat, s.clock.Now()); refusal != nil {
		return 0, nil, refusal
	}
	work, err := s.workLeft(ctx, caller, wait, seat)
	if err != nil {
		return 0, nil, err
	}
	if !isConfirmed {
		if work, err = s.readableWork(ctx, actor, work); err != nil {
			return 0, nil, err
		}
	}
	if refusal := work.CheckNothingLeft(crewID, seat, wait.Move.Before.Structure.Plan.NameOfSeat(seat), seat == caller.Seat, isConfirmed); refusal != nil {
		return 0, nil, refusal
	}
	said := wait.SayReady(caller, seat, editor.SessionID, s.clock.Now())
	if err := s.waiting.SaveReadiness(ctx, held.waiting.ChangeID, crewID, said); err != nil {
		return 0, nil, err
	}
	held.wait.Asked = append(said, slices.DeleteFunc(slices.Clone(wait.Asked), func(asked domain.SeatReadiness) bool {
		return slices.ContainsFunc(said, func(ready domain.SeatReadiness) bool { return ready.HoldID == asked.HoldID })
	})...)
	if !held.wait.IsOver() {
		return wait.Move.Crew.StructureID, nil, nil
	}
	missed, err := s.finish(ctx, editor.OwnerUserID, *held)
	return held.target.StructureID, missed, err
}

func (s *Service) readableWork(ctx context.Context, actor domain.Actor, work domain.SeatWork) (domain.SeatWork, error) {
	reads := map[int64]bool{}
	for _, threadID := range work.ThreadIDs() {
		access, err := s.threadAccess.ThreadReadAccess(ctx, actor, threadID)
		if err != nil {
			return work, err
		}
		reads[threadID] = access.ReadsContent()
	}
	return work.ReadableIn(reads), nil
}

func (s *Service) workLeft(ctx context.Context, caller domain.StructureCaller, wait domain.CrewWait, seat domain.SeatKey) (domain.SeatWork, error) {
	crewID, sessions := wait.Move.Crew.ID, wait.SessionsAnswered(caller, seat)
	if wait.Move.IsRemoval {
		return domain.SeatWork{}, nil
	}
	if slices.Contains(wait.Move.SeatsToStop(), seat) {
		return s.workOf(ctx, crewID, seat, sessions)
	}
	known, err := s.threads.ListStandingThreads(ctx, crewID)
	if err != nil {
		return domain.SeatWork{}, err
	}
	threadIDs := []int64{}
	for _, thread := range known {
		if slices.Contains(wait.ThreadsLeft(seat), thread.Key) {
			threadIDs = append(threadIDs, thread.ThreadID)
		}
	}
	requests, err := s.work.ListOpenRequests(ctx, sessions, threadIDs)
	return domain.SeatWork{Requests: requests}, err
}
