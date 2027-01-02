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
	var resumed *resumedCrewNotice
	if err := s.txMgr.WithinTx(ctx, func(txCtx context.Context) error {
		held, err := s.lockWait(txCtx, editor.OwnerUserID, crewID)
		if err != nil {
			return err
		}
		shownID = held.target.StructureID
		missed, resumed, err = s.finish(txCtx, editor.OwnerUserID, *held)
		return err
	}); err != nil {
		return StructureView{}, err
	}
	publishMissedWakeups(ctx, s.bus, s.clock, editor.OwnerUserID, missed)
	if resumed != nil {
		s.tellResumedCrews(ctx, []resumedCrewNotice{*resumed}, s.clock.Now().UTC())
	}
	return s.tellAndView(ctx, editor, domain.StructureVersion{StructureID: shownID}, nil)
}

func (s *Service) CancelWaiting(ctx context.Context, actor domain.Actor, crewID int64) (StructureView, error) {
	if refusal := domain.CheckSeatFilledByOwner(actor); refusal != nil {
		return StructureView{}, refusal
	}
	editor, refusal := domain.StructureEditorOf(actor)
	if refusal != nil {
		return StructureView{}, refusal
	}
	var structureID int64
	if err := s.txMgr.WithinTx(ctx, func(txCtx context.Context) error {
		crew, err := s.lockCrew(txCtx, editor.OwnerUserID, crewID, 0)
		if err != nil {
			return err
		}
		structureID = crew.StructureID
		held, err := s.waitIn(txCtx, editor.OwnerUserID, crew)
		if err != nil {
			return err
		}
		var waiting *domain.WaitingCrewChange
		if held != nil {
			waiting = &held.waiting
		}
		if refusal := domain.CheckCancelWaitingRemoval(waiting); refusal != nil {
			return refusal
		}
		if err := s.waiting.CancelWaitingRemoval(txCtx, held.waiting.ChangeID, crewID, s.clock.Now()); err != nil {
			return err
		}
		return s.tellCancelledRemoval(txCtx, held.wait)
	}); err != nil {
		return StructureView{}, err
	}
	return s.tellAndView(ctx, editor, domain.StructureVersion{StructureID: structureID}, nil)
}

func (s *Service) tellCancelledRemoval(ctx context.Context, wait domain.CrewWait) error {
	told := map[int64]bool{}
	line := wait.LineToCancelRemoval()
	for _, seat := range wait.Seats() {
		for _, sessionID := range wait.SessionsIn(seat.Seat) {
			if told[sessionID] {
				continue
			}
			told[sessionID] = true
			if err := s.seats.TellSession(ctx, sessionID, line, s.clock.Now()); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) ReadyForAgent(ctx context.Context, actor domain.Actor, crewID int64, seat domain.SeatKey, isConfirmed bool) (domain.StructureSheet, error) {
	return s.changeForAgent(ctx, actor, func(editor domain.StructureEditor) (StructureView, error) {
		var shownID int64
		var missed []domain.MissedWakeupNotice
		var resumed *resumedCrewNotice
		if err := s.txMgr.WithinTx(ctx, func(txCtx context.Context) error {
			var err error
			shownID, missed, resumed, err = s.sayReady(txCtx, actor, editor, crewID, seat, isConfirmed)
			return err
		}); err != nil {
			return StructureView{}, err
		}
		publishMissedWakeups(ctx, s.bus, s.clock, editor.OwnerUserID, missed)
		if resumed != nil {
			s.tellResumedCrews(ctx, []resumedCrewNotice{*resumed}, s.clock.Now().UTC())
		}
		return s.tellAndView(ctx, editor, domain.StructureVersion{StructureID: shownID}, nil)
	})
}

func (s *Service) sayReady(ctx context.Context, actor domain.Actor, editor domain.StructureEditor, crewID int64, seat domain.SeatKey, isConfirmed bool) (int64, []domain.MissedWakeupNotice, *resumedCrewNotice, error) {
	caller, err := s.callerOf(ctx, editor)
	if err != nil {
		return 0, nil, nil, err
	}
	crew, err := s.crews.GetCrewAtWork(ctx, editor.OwnerUserID, crewID)
	if err != nil {
		return 0, nil, nil, err
	}
	if !caller.Sees(crew) {
		return 0, nil, nil, domain.ErrNotFound
	}
	held, err := s.lockWait(ctx, editor.OwnerUserID, crewID)
	if err != nil {
		return 0, nil, nil, err
	}
	wait := held.wait
	if refusal := wait.IsOfCaller(caller); refusal != nil {
		return 0, nil, nil, refusal
	}
	if seat == "" {
		seat = caller.Seat
	}
	if refusal := wait.CheckReady(caller, seat, s.clock.Now()); refusal != nil {
		return 0, nil, nil, refusal
	}
	work, err := s.workLeft(ctx, caller, wait, seat)
	if err != nil {
		return 0, nil, nil, err
	}
	if !isConfirmed {
		if work, err = s.readableWork(ctx, actor, work); err != nil {
			return 0, nil, nil, err
		}
	}
	if refusal := work.CheckNothingLeft(crewID, seat, wait.Move.Before.Structure.Plan.NameOfSeat(seat), seat == caller.Seat, isConfirmed); refusal != nil {
		return 0, nil, nil, refusal
	}
	said := wait.SayReady(caller, seat, editor.SessionID, s.clock.Now())
	if err := s.waiting.SaveReadiness(ctx, held.waiting.ChangeID, crewID, said); err != nil {
		return 0, nil, nil, err
	}
	held.wait.Asked = append(said, slices.DeleteFunc(slices.Clone(wait.Asked), func(asked domain.SeatReadiness) bool {
		return slices.ContainsFunc(said, func(ready domain.SeatReadiness) bool { return ready.HoldID == asked.HoldID })
	})...)
	if !held.wait.IsOver() {
		return wait.Move.Crew.StructureID, nil, nil, nil
	}
	missed, resumed, err := s.finish(ctx, editor.OwnerUserID, *held)
	return held.target.StructureID, missed, resumed, err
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
