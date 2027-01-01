package messaging

import (
	"context"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
)

func (s *Service) SetGestureObserver(observer shared.GestureRule) { s.gestures = observer }

func (s *Service) observeGesture(ctx context.Context, asked domain.AskedGesture) {
	if s.gestures != nil {
		s.gestures.ObserveGesture(ctx, asked)
	}
}

func (s *Service) observeTowards(ctx context.Context, asked domain.AskedGesture, targets ...resolvedTarget) {
	asked.Targets = recordedTargets(targets)
	s.observeGesture(ctx, asked)
}

func (s *Service) observeOpening(ctx context.Context, actor domain.Actor, threadID int64, template string, named []resolvedTarget) {
	asked := domain.AskGesture(domain.StructureGestureOpenThread, threadID, actor)
	asked.Template, asked.Named = domain.PlanThreadKey(template), recordedTargets(named)
	s.observeGesture(ctx, asked)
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
