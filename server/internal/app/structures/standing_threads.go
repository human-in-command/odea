package structures

import (
	"context"

	"odea/server/internal/domain"
)

func (s *Service) settleStandingThreads(ctx context.Context, ownerUserID int64, crew domain.Crew, version domain.StructureVersion) error {
	plan, now := version.Plan, s.clock.Now()
	if crew.RemovedAt != nil {
		plan = domain.StructurePlan{}
	}
	known, err := s.threads.ListStandingThreads(ctx, crew.ID)
	if err != nil {
		return err
	}
	change := plan.SettleStandingThreads(known)
	if err := s.threads.LeaveStandingThreads(ctx, change.Left, now); err != nil {
		return err
	}
	seated, err := s.seats.ListSeatSessions(ctx, crew.ID)
	if err != nil {
		return err
	}
	for _, thread := range change.Opened {
		origin := domain.CrewThreadOrigin{
			CrewID: crew.ID, StructureID: version.StructureID, Version: version.Number, Kind: domain.StructureObjectThread, Key: thread.Key,
		}
		threadID, err := s.threads.OpenStandingThread(ctx, origin, thread.OpenFor(crew, ownerUserID, now), thread.HasOwnerPresent())
		if err != nil {
			return err
		}
		for _, seat := range thread.PresentSeats() {
			if err := s.threads.EnterStandingThread(ctx, threadID, seated[seat], now); err != nil {
				return err
			}
		}
		change.Kept[thread.Key] = threadID
	}
	if err := s.threads.ReserveThreadsToOwner(ctx, crew.ID, plan.ThreadsOfOwner()); err != nil {
		return err
	}
	chosen, err := s.crewDocuments.ListCrewDocuments(ctx, crew.ID)
	if err != nil {
		return err
	}
	for _, thread := range plan.Threads {
		if err := s.threads.PinThreadDocuments(ctx, change.Kept[thread.Key], version.PinsOf(thread, chosen), now); err != nil {
			return err
		}
	}
	return nil
}
