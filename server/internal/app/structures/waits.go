package structures

import (
	"context"
	"slices"

	"odea/server/internal/domain"
)

type heldWait struct {
	waiting domain.WaitingCrewChange
	wait    domain.CrewWait
	target  domain.StructureVersion
}

func (s *Service) waitsOf(ctx context.Context, ownerUserID int64, change crewChange, isNow bool) (map[int64]domain.CrewWait, error) {
	waits := map[int64]domain.CrewWait{}
	if !domain.WaitingGesture(change.record.Gesture).Valid() {
		return waits, nil
	}
	for _, planned := range change.moves {
		move, err := s.withLinked(ctx, planned)
		if err != nil {
			return nil, err
		}
		former, err := s.waitIn(ctx, ownerUserID, move.Crew)
		if err != nil {
			return nil, err
		}
		next := domain.CrewWait{Move: move}
		if next.Places, err = s.places.ListSeatPlaces(ctx, move.Crew.ID); err != nil {
			return nil, err
		}
		if former != nil {
			next.Asked = former.wait.AskedStillValid(move)
		}
		isWaiting := !isNow && !next.IsOver()
		if isWaiting {
			waits[move.Crew.ID] = next
		}
		if former == nil {
			continue
		}
		if err := s.replaceWait(ctx, *former, next, isWaiting); err != nil {
			return nil, err
		}
	}
	return waits, nil
}

func (s *Service) withLinked(ctx context.Context, move domain.CrewMove) (domain.CrewMove, error) {
	known, err := s.threads.ListStandingThreads(ctx, move.Crew.ID)
	return move.WithLinkedThreads(known), err
}

func (s *Service) replaceWait(ctx context.Context, former heldWait, next domain.CrewWait, isWaiting bool) error {
	if err := s.waiting.SettleCrewChange(ctx, former.waiting.ChangeID, next.Move.Crew.ID, domain.CrewChangeReplaced, s.clock.Now()); err != nil {
		return err
	}
	for _, seat := range former.wait.SeatsNoLongerAsked(next.Move) {
		if err := s.tellSessions(ctx, former.wait.SessionsIn(seat), former.wait.LineToUnask()); err != nil {
			return err
		}
	}
	if !isWaiting {
		return nil
	}
	for _, place := range next.PlacesToTellAgain(former.wait.Move) {
		hasPastRequests, err := s.hasPastRequests(ctx, next.Move, place)
		if err != nil {
			return err
		}
		if err := s.seats.TellSession(ctx, place.SessionID, next.LineToTellAgain(place, hasPastRequests), s.clock.Now()); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) waitIn(ctx context.Context, ownerUserID int64, crew domain.CrewAtWork) (*heldWait, error) {
	waiting, err := s.waiting.GetWaitingChange(ctx, crew.ID)
	if err != nil || waiting == nil {
		return nil, err
	}
	target, err := s.versions.GetStructureVersion(ctx, ownerUserID, waiting.StructureID, waiting.Version)
	if err != nil {
		return nil, err
	}
	moves, err := s.movesTo(ctx, ownerUserID, []domain.CrewAtWork{crew}, target)
	if err != nil {
		return nil, err
	}
	move, err := s.withLinked(ctx, moves[0])
	if err != nil {
		return nil, err
	}
	held := heldWait{waiting: *waiting, wait: domain.CrewWait{Move: move, Asked: waiting.Asked}, target: target}
	if waiting.Gesture == domain.CrewChangeRemove {
		held.wait.Move.After, held.wait.Move.IsRemoval = domain.StructureSnapshot{}, true
	}
	if held.wait.Places, err = s.places.ListSeatPlaces(ctx, crew.ID); err != nil {
		return nil, err
	}
	held.waiting.Seats = held.wait.Seats()
	return &held, nil
}

func (s *Service) lockWait(ctx context.Context, ownerUserID, crewID int64) (*heldWait, error) {
	if _, err := s.crews.GetCrew(ctx, ownerUserID, crewID); err != nil {
		return nil, err
	}
	seen, err := s.waiting.GetWaitingChange(ctx, crewID)
	if err != nil {
		return nil, err
	}
	if seen == nil {
		return nil, domain.NoWaitingChange()
	}
	crew, err := s.lockCrew(ctx, ownerUserID, crewID, seen.StructureID)
	if err != nil {
		return nil, err
	}
	held, err := s.waitIn(ctx, ownerUserID, crew)
	if err != nil {
		return nil, err
	}
	if held == nil || held.waiting.ChangeID != seen.ChangeID {
		return nil, domain.CrewMovedMeanwhile()
	}
	return held, nil
}

func (s *Service) askSeats(ctx context.Context, changeID int64, wait domain.CrewWait) error {
	places := wait.PlacesToAsk()
	asked := slices.Clone(wait.Asked)
	for _, place := range places {
		asked = append(asked, domain.SeatReadiness{HoldID: place.HoldID, Seat: place.Seat, AskedAt: s.clock.Now()})
	}
	if err := s.waiting.SaveReadiness(ctx, changeID, wait.Move.Crew.ID, asked); err != nil {
		return err
	}
	for _, place := range places {
		hasPastRequests, err := s.hasPastRequests(ctx, wait.Move, place)
		if err != nil {
			return err
		}
		if err := s.seats.TellSession(ctx, place.SessionID, wait.LineToAsk(place.Seat, hasPastRequests), s.clock.Now()); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) hasPastRequests(ctx context.Context, move domain.CrewMove, place domain.SeatPlace) (bool, error) {
	if !slices.Contains(move.SeatsToStop(), place.Seat) {
		return false, nil
	}
	requests, err := s.work.ListOpenRequests(ctx, []int64{place.SessionID}, nil)
	return len(domain.SeatWork{Requests: requests}.RequestsBeforeLink()) > 0, err
}

func (s *Service) finish(ctx context.Context, ownerUserID int64, held heldWait) ([]domain.MissedWakeupNotice, *resumedCrewNotice, error) {
	move := held.wait.Move
	if err := s.waiting.SettleCrewChange(ctx, held.waiting.ChangeID, move.Crew.ID, domain.CrewChangeApplied, s.clock.Now()); err != nil {
		return nil, nil, err
	}
	missed, resumed, err := s.move(ctx, ownerUserID, held.waiting.Gesture, move, held.target)
	if err != nil {
		return nil, nil, err
	}
	applied := crewChange{record: domain.StructureChangeRecord{StructureID: held.waiting.StructureID}, moves: []domain.CrewMove{move}}
	return missed, resumed, s.closeOutdated(ctx, ownerUserID, applied)
}
