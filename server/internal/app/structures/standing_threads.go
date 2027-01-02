package structures

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

func (s *Service) settleStandingThreads(ctx context.Context, ownerUserID int64, crew domain.Crew,
	former domain.StructurePlan, version domain.StructureVersion,
) error {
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
	if crew.RemovedAt == nil && len(change.Left) > 0 {
		if err := s.threadChanges.CloseStandingThreads(ctx, change.Left, now); err != nil {
			return err
		}
	}
	for _, origin := range known {
		if origin.LinkedAt == nil || change.Kept[origin.Key] != origin.ThreadID {
			continue
		}
		if err := s.threadLinks.KeepThreadReaders(ctx, origin.ThreadID, plan.ReadersKept(origin, version.StructureID)); err != nil {
			return err
		}
	}
	seated, err := s.seats.ListSeatSessions(ctx, crew.ID)
	if err != nil {
		return err
	}
	for key, threadID := range change.Kept {
		if err := s.updateKeptThread(ctx, ownerUserID, crew, former, plan, key, threadID, seated); err != nil {
			return err
		}
	}
	for _, thread := range change.Opened {
		origin := domain.CrewThreadOrigin{
			CrewID: crew.ID, StructureID: version.StructureID, Version: version.Number, Kind: domain.StructureObjectThread, Key: thread.Key,
		}
		threadID, err := s.threads.OpenStandingThread(ctx, origin, thread.OpenFor(crew, ownerUserID, now), thread.HasOwnerPresent())
		if err != nil {
			return err
		}
		if err := s.enterSeats(ctx, threadID, thread.PresentSeats(), seated, now); err != nil {
			return err
		}
		change.Kept[thread.Key] = threadID
	}
	if err := s.threads.ReserveThreadsToOwner(ctx, crew.ID, plan.ThreadsOfOwner(), now); err != nil {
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
	return s.threadEntries.SettleCrewWakes(ctx, crew.ID)
}

func (s *Service) updateKeptThread(ctx context.Context, ownerUserID int64, crew domain.Crew, former, plan domain.StructurePlan,
	key domain.PlanThreadKey, threadID int64, seated map[domain.SeatKey][]int64,
) error {
	now := s.clock.Now()
	if text := plan.TextChangedSince(former, key, crew.Name); !text.IsEmpty() {
		if err := s.threadChanges.RewriteStandingThread(ctx, threadID, text, now); err != nil {
			return err
		}
	}
	for _, seat := range plan.SeatsLeaving(former, key) {
		if err := s.threadChanges.LeaveStandingThread(ctx, threadID, seated[seat], now); err != nil {
			return err
		}
	}
	entrants := plan.EntrantsSince(former, key)
	if entrants.Owner {
		if err := s.threadEntries.EnterOwner(ctx, threadID, ownerUserID, now); err != nil {
			return err
		}
	}
	return s.enterSeats(ctx, threadID, entrants.Seats, seated, now)
}

func (s *Service) enterSeats(ctx context.Context, threadID int64, seats []domain.SeatKey, seated map[domain.SeatKey][]int64, now time.Time) error {
	for _, seat := range seats {
		if err := s.threadEntries.EnterStandingThread(ctx, threadID, seat, seated[seat], now); err != nil {
			return err
		}
	}
	return nil
}
