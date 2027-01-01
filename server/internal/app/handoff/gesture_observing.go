package handoff

import (
	"context"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

func (s *Service) SetGestureObserver(observer ports.GestureObserver) { s.gestures = observer }

func (s *Service) observeRequestedSetup(ctx context.Context, actor domain.Actor, creation requestHandoffCreation) {
	if s.gestures == nil || creation.trigger != domain.HandoffTriggerManual {
		return
	}
	asked := domain.AskGesture(domain.StructureGestureChangeLevel, 0, actor)
	asked.Targets = []domain.RecordedActor{{Agent: creation.sess.AgentID, Session: creation.sess.ID}}
	asked.Run = domain.AskedRun{Tool: creation.prep.Tool, Model: creation.prep.Model, Effort: creation.prep.Reasoning, Level: domain.CognitiveLevel(creation.prep.Level)}
	s.gestures.ObserveGesture(ctx, asked)
}
