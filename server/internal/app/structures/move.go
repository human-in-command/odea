package structures

import (
	"context"
	"slices"

	"odea/server/internal/domain"
)

func (s *Service) movesTo(ctx context.Context, ownerUserID int64, crews []domain.CrewAtWork, target domain.StructureVersion) ([]domain.CrewMove, error) {
	moves := make([]domain.CrewMove, 0, len(crews))
	former := map[VersionRef]domain.StructureSnapshot{}
	for _, crew := range crews {
		followed := VersionRef{StructureID: crew.StructureID, Number: crew.Version}
		if _, known := former[followed]; !known {
			before, err := s.versions.GetStructureVersion(ctx, ownerUserID, crew.StructureID, crew.Version)
			if err != nil {
				return nil, err
			}
			former[followed] = before.Snapshot()
		}
		moves = append(moves, domain.CrewMove{
			Crew: crew, Before: former[followed], After: target.Snapshot(), IsReplacement: crew.StructureID != target.StructureID,
		})
	}
	return moves, nil
}

func (s *Service) move(ctx context.Context, ownerUserID int64, gesture domain.CrewChangeGesture, move domain.CrewMove, target domain.StructureVersion) ([]domain.MissedWakeupNotice, *resumedCrewNotice, error) {
	next := move.Crew.Crew
	wasPausedForWakeups := move.Crew.Mode == domain.CrewBlocks && move.Crew.IsPaused()
	switch gesture {
	case domain.CrewChangeSwitchMode:
		next.Mode = move.NextMode()
	case domain.CrewChangeRemove:
		removedAt := s.clock.Now()
		next.RemovedAt = &removedAt
	default:
		next.StructureID, next.Version = target.StructureID, target.Number
	}
	if err := s.crews.UpdateCrew(ctx, next); err != nil {
		return nil, nil, err
	}
	var missed []domain.MissedWakeupNotice
	if gesture == domain.CrewChangeSwitchMode {
		var resumed *resumedCrewNotice
		if next.Mode == domain.CrewObserves && s.pauses != nil {
			if err := s.pauses.ClearCrewPause(ctx, next.ID); err != nil {
				return nil, nil, err
			}
			if wasPausedForWakeups {
				var err error
				if missed, err = s.pauses.ResumeCrewOverdueWakeups(ctx, next.ID, s.clock.Now().UTC(), s.location); err != nil {
					return nil, nil, err
				}
				resumed = &resumedCrewNotice{crewID: next.ID, crewName: next.Name, plan: move.Before.Structure.Plan}
			}
		}
		return missed, resumed, nil
	}
	if gesture == domain.CrewChangeRemove {
		missed, err := s.dissolve(ctx, ownerUserID, next, move, wasPausedForWakeups)
		return missed, nil, err
	}
	if err := s.threadChanges.KeepDetachedReaders(ctx, next.ID, target.StructureID, move.KeptSeats()); err != nil {
		return nil, nil, err
	}
	if err := s.settleSeats(ctx, ownerUserID, move); err != nil {
		return nil, nil, err
	}
	if err := s.settleStandingThreads(ctx, ownerUserID, next, move.Before.Structure.Plan, target); err != nil {
		return nil, nil, err
	}
	if err := s.threadChanges.KeepDetachedReaders(ctx, next.ID, target.StructureID, move.KeptSeats()); err != nil {
		return nil, nil, err
	}
	return missed, nil, s.settler.raisePending(ctx, move)
}

func (s *Service) dissolve(ctx context.Context, ownerUserID int64, crew domain.Crew, move domain.CrewMove, wasPausedForWakeups bool) ([]domain.MissedWakeupNotice, error) {
	now := s.clock.Now()
	known, err := s.threads.ListStandingThreads(ctx, crew.ID)
	if err != nil {
		return nil, err
	}
	templates, err := s.threads.ListOpenTemplateThreads(ctx, crew.ID)
	if err != nil {
		return nil, err
	}
	change := domain.SettleDissolvedThreads(append(known, templates...))
	if s.planWakeups != nil {
		if err := s.planWakeups.StopCrewWakeups(ctx, crew.ID, "crew_removed", now); err != nil {
			return nil, err
		}
	}
	if len(change.Close) > 0 {
		if err := s.threadChanges.CloseStandingThreads(ctx, change.Close, domain.StandingThreadClosedLine(true), now); err != nil {
			return nil, err
		}
	}
	var missed []domain.MissedWakeupNotice
	if wasPausedForWakeups && s.pauses != nil {
		if missed, err = s.pauses.ResumeCrewOverdueWakeups(ctx, crew.ID, now.UTC(), s.location); err != nil {
			return nil, err
		}
	}
	if err := s.threads.LeaveStandingThreads(ctx, change.Left, now); err != nil {
		return nil, err
	}
	if s.threadChanges != nil {
		if err := s.threadChanges.KeepDetachedReaders(ctx, crew.ID, 0, nil); err != nil {
			return nil, err
		}
	}
	if err := s.settleSeats(ctx, ownerUserID, move); err != nil {
		return nil, err
	}
	if err := s.threadEntries.SettleCrewWakes(ctx, crew.ID); err != nil {
		return nil, err
	}
	return missed, s.settler.dropPending(ctx, crew.ID)
}

func (s *Service) settleSeats(ctx context.Context, ownerUserID int64, move domain.CrewMove) error {
	human, err := s.owners.GetOwnerHuman(ctx, ownerUserID)
	if err != nil {
		return err
	}
	holders, err := s.seats.ListSeatHolders(ctx, move.Crew.ID)
	if err != nil {
		return err
	}
	stopped, takenOver, err := s.stopSeats(ctx, ownerUserID, move)
	if err != nil {
		return err
	}
	freed, err := s.seats.EndOtherSeatHolds(ctx, move.Crew.ID, move.KeptSeats(), s.clock.Now())
	if err != nil {
		return err
	}
	seated, err := s.seats.ListSeatSessions(ctx, move.Crew.ID)
	if err != nil {
		return err
	}
	move.TakenOver = takenOver
	return s.tellMovedSeats(ctx, move, holders, human, stopped, freed, seated)
}

func (s *Service) tellMovedSeats(ctx context.Context, move domain.CrewMove, holders map[domain.SeatKey][]string, human domain.WelcomeAskHuman,
	stopped, freed, seated map[domain.SeatKey][]int64,
) error {
	kept := move.KeptSeats()
	lines := move.LinesToSeats(holders, human)
	for _, former := range move.Before.Structure.Plan.Seats {
		seat := former.Key
		if slices.Contains(kept, seat) && lines[seat] != "" {
			if err := s.tellSessions(ctx, seated[seat], lines[seat]); err != nil {
				return err
			}
		}
	}
	if err := s.tellLeavingSeats(ctx, move.Before.Structure.Plan.Seats, kept, stopped, move.LineToStoppedSeat); err != nil {
		return err
	}
	return s.tellLeavingSeats(ctx, move.Before.Structure.Plan.Seats, kept, freed, move.LineToFreedSeat)
}

func (s *Service) tellLeavingSeats(ctx context.Context, planned []domain.Seat, kept []domain.SeatKey,
	bySeat map[domain.SeatKey][]int64, lineOf func(domain.SeatKey) string,
) error {
	told := map[domain.SeatKey]bool{}
	for _, former := range planned {
		seat := former.Key
		if slices.Contains(kept, seat) || len(bySeat[seat]) == 0 {
			continue
		}
		told[seat] = true
		if err := s.tellSessions(ctx, bySeat[seat], lineOf(seat)); err != nil {
			return err
		}
	}
	for seat, sessions := range bySeat {
		if !told[seat] && len(sessions) > 0 {
			if err := s.tellSessions(ctx, sessions, lineOf(seat)); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) stopSeats(ctx context.Context, ownerUserID int64, move domain.CrewMove) (map[domain.SeatKey][]int64, map[domain.SeatKey]int, error) {
	if move.IsRemoval {
		stopped, err := s.places.StopCrewLaunchedHolds(ctx, move.Crew.ID, s.clock.Now())
		return stopped, nil, err
	}
	stopped := map[domain.SeatKey][]int64{}
	leaving := move.SeatsToStop()
	if len(leaving) == 0 {
		return stopped, nil, nil
	}
	loads, err := s.places.ListSeatPlaceLoads(ctx, move.Crew.ID)
	if err != nil {
		return nil, nil, err
	}
	takenOver := map[domain.SeatKey]int{}
	for _, load := range loads {
		if load.SessionID != 0 && slices.Contains(leaving, load.Seat) {
			stopped[load.Seat] = append(stopped[load.Seat], load.SessionID)
		}
	}
	for _, seat := range leaving {
		passed, err := s.passWork(ctx, ownerUserID, move, seat, stopped[seat], loads)
		if err != nil {
			return nil, nil, err
		}
		if passed > 0 {
			takenOver[seat] = passed
		}
		if err := s.places.StopSeat(ctx, move.Crew.ID, seat, move.SeatToCountFor(seat), s.clock.Now()); err != nil {
			return nil, nil, err
		}
	}
	return stopped, takenOver, nil
}

func (s *Service) passWork(ctx context.Context, ownerUserID int64, move domain.CrewMove, seat domain.SeatKey, sessions []int64, loads []domain.SeatPlaceLoad) (int, error) {
	receivers := move.ReceiversOf(seat, loads)
	if len(receivers) == 0 {
		return 0, nil
	}
	work, err := s.workOf(ctx, move.Crew.ID, seat, sessions)
	if err != nil || work.IsEmpty() {
		return 0, err
	}
	shares, err := s.shareWork(ctx, work, receivers)
	if err != nil {
		return 0, err
	}
	left := len(work.Requests)
	for index, share := range shares {
		if len(share.Work.Requests) == 0 {
			continue
		}
		passed, err := s.work.PassRequests(ctx, domain.SeatRequestPass{
			OwnerUserID: ownerUserID, MessageIDs: share.Work.RequestIDs(), FromSessions: sessions, ToSession: share.Receiver.SessionID,
		}, s.clock.Now())
		if err != nil {
			return 0, err
		}
		shares[index].Work = share.Work.PassedOnly(passed)
		left -= len(passed)
		for place := range loads {
			if loads[place].HoldID == share.Receiver.HoldID {
				loads[place].OpenRequests += len(passed)
			}
		}
	}
	shares[0].Work.Others = left
	for _, share := range shares {
		if share.Work.IsEmpty() {
			continue
		}
		if err := s.seats.TellSession(ctx, share.Receiver.SessionID, share.Work.LineToReceiver(move.Before.Structure.Plan.NameOfSeat(seat), move.Crew.Name), s.clock.Now()); err != nil {
			return 0, err
		}
	}
	return len(work.Requests) - left, nil
}

func (s *Service) shareWork(ctx context.Context, work domain.SeatWork, receivers []domain.SeatPlaceLoad) ([]domain.SeatWorkShare, error) {
	pastRequests := work.RequestsBeforeLink()
	if len(pastRequests) == 0 {
		return work.ShareAmong(receivers, nil), nil
	}
	sessions := make([]int64, 0, len(receivers))
	for _, receiver := range receivers {
		sessions = append(sessions, receiver.SessionID)
	}
	readers, err := s.work.ListRequestReaders(ctx, pastRequests, sessions)
	return work.ShareAmong(receivers, readers), err
}

func (s *Service) workOf(ctx context.Context, crewID int64, seat domain.SeatKey, sessions []int64) (domain.SeatWork, error) {
	var work domain.SeatWork
	var err error
	if work.Requests, err = s.work.ListOpenRequests(ctx, sessions, nil); err != nil {
		return work, err
	}
	work.Threads, err = s.work.ListOpenedThreads(ctx, crewID, seat)
	return work, err
}

func (s *Service) tellSessions(ctx context.Context, sessions []int64, line string) error {
	for _, sessionID := range sessions {
		if err := s.seats.TellSession(ctx, sessionID, line, s.clock.Now()); err != nil {
			return err
		}
	}
	return nil
}
