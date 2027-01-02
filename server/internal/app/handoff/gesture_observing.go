package handoff

import (
	"context"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
)

func (s *Service) SetGestureObserver(observer shared.GestureRule) { s.gestures = observer }

func (s *Service) observeRequestedSetup(ctx context.Context, actor domain.Actor, creation requestHandoffCreation) error {
	if s.gestures == nil || creation.trigger != domain.HandoffTriggerManual {
		return nil
	}
	asked := domain.AskGesture(domain.StructureGestureChangeLevel, 0, actor)
	asked.Targets = []domain.RecordedActor{{Agent: creation.sess.AgentID, Session: creation.sess.ID}}
	asked.IsHandover = true
	asked.Run = domain.AskedRun{Tool: creation.prep.Tool, Model: creation.prep.Model, Effort: creation.prep.Reasoning, Level: domain.CognitiveLevel(creation.prep.Level)}
	return s.gestures.ObserveGesture(ctx, asked)
}
