package session

import (
	"context"
	"errors"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
)

func (s *Service) SetGestureObserver(observer shared.GestureRule) { s.gestures = observer }

func (s *Service) enterInvitedThreads(ctx context.Context, agentID, sessionID int64, now time.Time) error {
	held, err := s.heldInvitations(ctx, agentID, sessionID, now)
	if err != nil {
		return err
	}
	_, err = s.stores.Bindings.AcceptPendingInvitations(ctx, agentID, sessionID, held, now)
	return err
}

func (s *Service) heldInvitations(ctx context.Context, agentID, sessionID int64, now time.Time) ([]int64, error) {
	if s.gestures == nil {
		return nil, nil
	}
	waiting, err := s.stores.Invitations.ListWaitingInvitations(ctx, agentID, now)
	if err != nil {
		return nil, err
	}
	var held []int64
	for _, invitation := range waiting {
		if invitation.InvitedBy == 0 {
			continue
		}
		observed := s.gestures.ObserveGesture(ctx, invitation.AskEntry(agentID, sessionID))
		if observed == nil {
			continue
		}
		held = append(held, invitation.ThreadID)
		var stopped *domain.StoppedGesture
		if !errors.As(observed, &stopped) {
			continue
		}
		if err := s.holdInvitation(ctx, invitation, sessionID, stopped, now); err != nil {
			return nil, err
		}
	}
	return held, nil
}

func (s *Service) holdInvitation(ctx context.Context, invitation domain.WaitingInvitation, sessionID int64, stopped *domain.StoppedGesture, now time.Time) error {
	isFirst, err := s.stores.Invitations.HoldInvitation(ctx, invitation.ID, now)
	if err != nil || !isFirst {
		return err
	}
	_ = s.gestures.StopGesture(ctx, stopped, domain.KeptGesture{})
	if invitation.InviterSession == 0 {
		return nil
	}
	arrived, err := s.stores.Queries.GetSessionByID(ctx, sessionID)
	if err != nil {
		return err
	}
	return s.stores.Invitations.TellInviter(ctx, invitation.InviterSession, invitation.HeldLine(arrived.Handle()+"#"+arrived.Code, stopped), now)
}
