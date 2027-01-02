package messaging

import (
	"context"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
)

func (s *Service) SetGestureObserver(observer shared.GestureRule) { s.gestures = observer }

func (s *Service) observeGesture(ctx context.Context, asked domain.AskedGesture) error {
	if s.gestures == nil {
		return nil
	}
	return s.gestures.ObserveGesture(ctx, asked)
}

func (s *Service) observeTowards(ctx context.Context, asked domain.AskedGesture, targets ...resolvedTarget) error {
	asked.Targets = recordedTargets(targets)
	return s.observeGesture(ctx, asked)
}

func (s *Service) observeOpening(ctx context.Context, actor domain.Actor, threadID int64, template string, addressed domain.AddressedSeat, named []resolvedTarget) error {
	asked := domain.AskGesture(domain.StructureGestureOpenThread, threadID, actor)
	asked.Template, asked.Addressed, asked.Named = domain.PlanThreadKey(template), addressed, recordedTargets(named)
	return s.observeGesture(ctx, asked)
}

func recordedTargets(targets []resolvedTarget) []domain.RecordedActor {
	recorded := make([]domain.RecordedActor, 0, len(targets))
	for _, target := range targets {
		actor := domain.RecordedActor{Agent: target.agentID}
		if target.sessionID != nil {
			actor.Session = *target.sessionID
		}
		recorded = append(recorded, actor)
	}
	return recorded
}
