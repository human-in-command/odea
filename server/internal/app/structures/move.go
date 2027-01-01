package structures

import (
	"context"
	"slices"

	"odea/server/internal/domain"
)

func (s *Service) movesTo(ctx context.Context, ownerUserID int64, crews []domain.CrewAtWork, target domain.StructureVersion) ([]domain.CrewMove, error) {
	moves := make([]domain.CrewMove, 0, len(crews))
	former := map[int]domain.StructureSnapshot{}
	for _, crew := range crews {
		if _, known := former[crew.Version]; !known {
			before, err := s.versions.GetStructureVersion(ctx, ownerUserID, crew.StructureID, crew.Version)
			if err != nil {
				return nil, err
			}
			former[crew.Version] = before.Snapshot()
		}
		moves = append(moves, domain.CrewMove{Crew: crew, Before: former[crew.Version], After: target.Snapshot()})
	}
	return moves, nil
}

func (s *Service) move(ctx context.Context, ownerUserID int64, change crewChange) error {
	if len(change.moves) == 0 {
		return nil
	}
	human, err := s.owners.GetOwnerHuman(ctx, ownerUserID)
	if err != nil {
		return err
	}
	for _, move := range change.moves {
		next := move.Crew.Crew
		switch change.record.Gesture {
		case domain.CrewChangeSwitchMode:
			next.Mode = move.NextMode()
		case domain.CrewChangeRemove:
			removedAt := s.clock.Now()
			next.RemovedAt = &removedAt
		default:
			next.StructureID, next.Version = change.record.StructureID, change.record.Version
		}
		if err := s.crews.UpdateCrew(ctx, next); err != nil {
			return err
		}
		if change.record.Gesture == domain.CrewChangeSwitchMode {
			continue
		}
		if err := s.settleSeats(ctx, move, human); err != nil {
			return err
		}
		if err := s.settleStandingThreads(ctx, ownerUserID, next, move.Before.Structure.Plan, change.target); err != nil {
			return err
		}
		if change.record.Gesture == domain.CrewChangeRemove {
			if err := s.settler.dropPending(ctx, next.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) settleSeats(ctx context.Context, move domain.CrewMove, human domain.WelcomeAskHuman) error {
	holders, err := s.seats.ListSeatHolders(ctx, move.Crew.ID)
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
	for seat, line := range move.LinesToSeats(holders, human) {
		for _, sessionID := range slices.Concat(freed[seat], seated[seat]) {
			if err := s.seats.TellSession(ctx, sessionID, line, s.clock.Now()); err != nil {
				return err
			}
		}
	}
	return nil
}
