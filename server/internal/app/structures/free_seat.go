package structures

import (
	"cmp"
	"context"
	"errors"

	"odea/server/internal/domain"
)

func (s *Service) Free(ctx context.Context, actor domain.Actor, crewID int64, key domain.SeatKey, sessionID int64) (StructureView, error) {
	if refusal := domain.CheckSeatFreedByOwner(actor); refusal != nil {
		return StructureView{}, refusal
	}
	editor := domain.StructureEditor{OwnerUserID: actor.UserID}
	var structureID int64
	if err := s.txMgr.WithinTx(ctx, func(txCtx context.Context) error {
		crew, err := s.lockCrew(txCtx, actor.UserID, crewID, 0)
		if err != nil {
			return err
		}
		structureID = crew.StructureID
		occupancy, err := s.occupants.LockSeatOccupancy(txCtx, crewID, sessionID)
		if errors.Is(err, domain.ErrNotFound) {
			return domain.SeatNotHeldBySession()
		}
		if err != nil {
			return err
		}
		if refusal := occupancy.CheckFreed(key); refusal != nil {
			return refusal
		}
		return s.freeOccupancy(txCtx, actor.UserID, crew, occupancy)
	}); err != nil {
		return StructureView{}, err
	}
	return s.tellAndView(ctx, editor, domain.StructureVersion{StructureID: structureID}, nil)
}

func (s *Service) freeOccupancy(ctx context.Context, ownerUserID int64, crew domain.CrewAtWork, occupancy domain.SeatOccupancy) error {
	now := s.clock.Now()
	version, err := s.versions.GetStructureVersion(ctx, ownerUserID, crew.StructureID, crew.Version)
	if err != nil {
		return err
	}
	threads, err := s.occupants.ListSeatStandingThreads(ctx, crew.ID, occupancy.SessionID)
	if err != nil {
		return err
	}
	threadIDs := make([]int64, 0, len(threads))
	for _, thread := range threads {
		threadIDs = append(threadIDs, thread.ThreadID)
	}
	kept, err := s.work.ListOpenRequests(ctx, []int64{occupancy.SessionID}, threadIDs)
	if err != nil {
		return err
	}
	freed := domain.FreedSeat{
		Seat: cmp.Or(version.Plan.NameOfSeat(occupancy.Seat), string(occupancy.Seat)), Crew: crew.Name, Kept: domain.SeatWork{Requests: kept},
	}.Leaving(threads)
	for _, thread := range freed.Left {
		if err := s.threadChanges.LeaveStandingThread(ctx, thread.ThreadID, []int64{occupancy.SessionID}, now); err != nil {
			return err
		}
	}
	if err := s.occupants.EndSeatHold(ctx, ownerUserID, occupancy.HoldID, domain.SeatHoldFreedByOwner, now); err != nil {
		return err
	}
	human, err := s.owners.GetOwnerHuman(ctx, ownerUserID)
	if err != nil {
		return err
	}
	return s.occupants.TellFreedSession(ctx, occupancy.SessionID, freed.LineToSession(human), now)
}

func (s *Service) occupantsOf(ctx context.Context, editor domain.StructureEditor, crews []domain.CrewAtWork) ([]domain.SeatOccupant, error) {
	if editor.SessionID != nil || len(crews) == 0 {
		return nil, nil
	}
	crewIDs := make([]int64, 0, len(crews))
	for _, crew := range crews {
		crewIDs = append(crewIDs, crew.ID)
	}
	return s.occupants.ListSeatOccupants(ctx, crewIDs)
}
