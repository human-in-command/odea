package structures

import (
	"cmp"
	"context"
	"errors"
	"time"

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
	kept, err := s.passOnRequests(ctx, crew.ID, occupancy, now)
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

func (s *Service) passOnRequests(ctx context.Context, crewID int64, occupancy domain.SeatOccupancy, now time.Time) ([]domain.SeatWorkRequest, error) {
	opened, err := s.occupants.ListOpenCrewThreads(ctx, crewID)
	if err != nil {
		return nil, err
	}
	threadIDs := make([]int64, 0, len(opened))
	for _, thread := range opened {
		threadIDs = append(threadIDs, thread.ThreadID)
	}
	if _, err := s.occupants.PassOnRequests(ctx, domain.SeatLeave{
		CrewID: crewID, Lineages: []int64{occupancy.Lineage}, Cause: domain.RequestMoveSeatFreed, Threads: threadIDs,
	}, now); err != nil {
		return nil, err
	}
	return s.work.ListOpenRequests(ctx, []int64{occupancy.SessionID}, threadIDs)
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
