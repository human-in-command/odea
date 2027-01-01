package structures

import (
	"context"
	"slices"

	"odea/server/internal/domain"
)

func (s *Service) follow(ctx context.Context, editor domain.StructureEditor, crews []domain.CrewAtWork,
	gesture domain.CrewChangeGesture, version domain.StructureVersion, decision Decision,
) error {
	moves := make([]domain.CrewMove, 0, len(crews))
	former := map[int]domain.StructureSnapshot{}
	for _, crew := range crews {
		if _, known := former[crew.Version]; !known {
			before, err := s.versions.GetStructureVersion(ctx, editor.OwnerUserID, crew.StructureID, crew.Version)
			if err != nil {
				return err
			}
			former[crew.Version] = before.Snapshot()
		}
		moves = append(moves, domain.CrewMove{Crew: crew, Before: former[crew.Version], After: version.Snapshot()})
	}
	return s.move(ctx, editor, moves, gesture, version, decision)
}

func (s *Service) move(ctx context.Context, editor domain.StructureEditor, moves []domain.CrewMove,
	gesture domain.CrewChangeGesture, version domain.StructureVersion, decision Decision,
) error {
	caller, err := s.callerOf(ctx, editor)
	if err != nil {
		return err
	}
	if refusal := caller.CheckCrewMoves(moves, decision.IsConfirmed); refusal != nil {
		return refusal
	}
	human, err := s.owners.GetOwnerHuman(ctx, editor.OwnerUserID)
	if err != nil {
		return err
	}
	touched := make([]domain.StructureChangeCrew, 0, len(moves))
	for _, move := range moves {
		next := move.Crew.Crew
		next.StructureID, next.Version = version.StructureID, version.Number
		if gesture == domain.CrewChangeRemove {
			removedAt := s.clock.Now()
			next.RemovedAt = &removedAt
		}
		if err := s.crews.UpdateCrew(ctx, next); err != nil {
			return err
		}
		if err := s.settleSeats(ctx, move, human); err != nil {
			return err
		}
		if err := s.settleStandingThreads(ctx, editor.OwnerUserID, next, move.Before.Structure.Plan, version); err != nil {
			return err
		}
		if gesture == domain.CrewChangeRemove {
			if err := s.settler.dropPending(ctx, next.ID); err != nil {
				return err
			}
		}
		touched = append(touched, formerCrew(move.Crew, next.Mode))
	}
	return s.record(ctx, editor, gesture, version, decision.Reason, touched...)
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

func formerCrew(crew domain.CrewAtWork, mode domain.CrewMode) domain.StructureChangeCrew {
	return domain.StructureChangeCrew{
		CrewID: crew.ID, FormerStructureID: crew.StructureID, FormerVersion: crew.Version, FormerMode: crew.Mode, Mode: mode,
	}
}
