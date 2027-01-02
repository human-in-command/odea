package structures

import (
	"context"
	"slices"

	"odea/server/internal/domain"
)

func (s *Service) followReady(ctx context.Context, change domain.WaitingCrewChange, seen heldWait) (bool, error) {
	if followups, err := s.readyToFollow(ctx, seen); err != nil || len(followups) == 0 {
		return false, err
	}
	hasFollowed := false
	err := s.txMgr.WithinTx(ctx, func(txCtx context.Context) error {
		held, err := s.lockWait(txCtx, change.OwnerUserID, change.CrewID)
		if err != nil {
			return err
		}
		followups, err := s.readyToFollow(txCtx, *held)
		if err != nil {
			return err
		}
		for _, followup := range followups {
			if err := s.tellReady(txCtx, *held, followup); err != nil {
				return err
			}
		}
		hasFollowed = len(followups) > 0
		return nil
	})
	return hasFollowed, err
}

func (s *Service) readyToFollow(ctx context.Context, held heldWait) ([]domain.ReadyFollowup, error) {
	crewID := held.wait.Move.Crew.ID
	kept, err := s.readyWaits.ListReadyWaits(ctx, held.waiting.ChangeID, crewID)
	if err != nil {
		return nil, err
	}
	pauses, err := s.readyWaits.ListSeatPauses(ctx, crewID)
	return held.wait.FollowReady(kept, pauses, s.clock.Now().UTC()), err
}

func (s *Service) tellReady(ctx context.Context, held heldWait, followup domain.ReadyFollowup) error {
	sessions := make([]int64, 0, len(followup.Tell))
	for _, place := range followup.Tell {
		sessions = append(sessions, place.SessionID)
	}
	if !followup.IsToItsSeat() && len(sessions) > 0 {
		chosen, err := s.settler.relays.ChooseLeastLoaded(ctx, followup.Lineages())
		if err != nil {
			return err
		}
		sessions = slices.DeleteFunc(sessions, func(session int64) bool { return session != chosen })
		for _, place := range followup.Tell {
			if place.SessionID == chosen {
				followup.Wait.Told = append(slices.Clone(followup.Wait.Told), place.Lineage)
			}
		}
	}
	if err := s.readyWaits.SaveReadyWait(ctx, held.waiting.ChangeID, held.wait.Move.Crew.ID, followup.Wait); err != nil {
		return err
	}
	if followup.IsToItsSeat() {
		for _, place := range followup.Tell {
			hasPastRequests, err := s.hasPastRequests(ctx, held.wait.Move, place)
			if err != nil {
				return err
			}
			if err := s.seats.TellSession(ctx, place.SessionID, held.wait.LineToFollow(followup, hasPastRequests), s.clock.Now()); err != nil {
				return err
			}
		}
		return nil
	}
	return s.tellSessions(ctx, sessions, held.wait.LineToFollow(followup, false))
}
