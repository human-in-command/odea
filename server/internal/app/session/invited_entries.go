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
	waiting, err := s.stores.Bindings.ListWaitingInvitations(ctx, agentID, now)
	if err != nil {
		return nil, err
	}
	var held []int64
	for _, invitation := range waiting {
		if invitation.InvitedBy == 0 {
			continue
		}
		asked := domain.AskedGesture{
			Kind: domain.StructureGestureEnterThread, Thread: invitation.ThreadID, By: domain.RecordedActor{Agent: invitation.InvitedBy},
			Targets: []domain.RecordedActor{{Agent: agentID, Session: sessionID}},
		}
		if err := s.gestures.ObserveGesture(ctx, asked); err != nil {
			held = append(held, invitation.ThreadID)
			var stopped *domain.StoppedGesture
			if errors.As(err, &stopped) {
				_ = s.gestures.StopGesture(ctx, stopped, domain.KeptGesture{})
			}
		}
	}
	return held, nil
}
