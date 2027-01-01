package launch

import (
	"context"
	"strings"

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

func (s *Service) observeLaunch(ctx context.Context, input launchCreationInput, entered *int64) error {
	asked := domain.AskGesture(domain.StructureGestureLaunchSession, 0, input.actor)
	if entered != nil {
		asked.Thread = *entered
	}
	asked.Seat, asked.Run.Level = domain.SeatKey(strings.TrimSpace(input.in.Seat)), input.level
	return s.observeGesture(ctx, asked)
}

func (s *Service) observeOpeningLaunch(ctx context.Context, actor domain.Actor, in LaunchSessionInput) error {
	asked := domain.AskGesture(domain.StructureGestureLaunchSession, 0, actor)
	asked.Seat, asked.OpensThread = domain.SeatKey(strings.TrimSpace(in.Seat)), true
	return s.observeGesture(ctx, asked)
}

func (s *Service) observeRepeatedLaunch(ctx context.Context, failed domain.Action) error {
	if failed.RequesterSessionID == nil {
		return nil
	}
	asked := domain.AskedGesture{
		Kind: domain.StructureGestureLaunchSession, By: domain.RecordedActor{Session: *failed.RequesterSessionID}, Repeats: failed.ID,
		Run: domain.AskedRun{Level: domain.CognitiveLevel(domain.ParseActionLaunchLevel(failed.Parameters))},
	}
	if failed.RequesterAgentID != nil {
		asked.By.Agent = *failed.RequesterAgentID
	}
	if failed.OriginThreadID != nil {
		asked.Thread = *failed.OriginThreadID
	}
	return s.observeGesture(ctx, asked)
}

func (s *Service) observeEffort(ctx context.Context, actor domain.Actor, session domain.SessionDetail, effort string) error {
	asked := domain.AskGesture(domain.StructureGestureChangeLevel, 0, actor)
	asked.Targets = []domain.RecordedActor{{Agent: session.AgentID, Session: session.ID}}
	asked.Run = domain.AskedRun{Tool: session.AgentType, Model: session.Model, Effort: effort}
	return s.observeGesture(ctx, asked)
}
