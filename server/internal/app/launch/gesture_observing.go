package launch

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (s *Service) SetGestureObserver(observer shared.GestureRule) { s.gestures = observer }

func (s *Service) observeGesture(ctx context.Context, asked domain.AskedGesture) error {
	if s.gestures == nil {
		return nil
	}
	return s.gestures.ObserveGesture(ctx, asked)
}

func (s *Service) observeLaunch(ctx context.Context, input launchCreationInput, entered *int64) error {
	return s.observeLaunchRun(ctx, input.actor, input.in, entered, domain.AskedRun{Level: input.level}, false)
}

func (s *Service) observeLaunchRun(ctx context.Context, actor domain.Actor, input LaunchSessionInput, entered *int64, run domain.AskedRun, deferUnknownLevel bool) error {
	asked := domain.AskGesture(domain.StructureGestureLaunchSession, 0, actor)
	if entered != nil {
		asked.Thread = *entered
	}
	asked.Seat = domain.SeatKey(strings.TrimSpace(input.Seat))
	asked.Run = run
	asked.DeferUnknownLevel = deferUnknownLevel
	return s.observeGesture(ctx, asked)
}

func (s *Service) observeOpeningLaunch(ctx context.Context, actor domain.Actor, input LaunchSessionInput, level domain.CognitiveLevel) error {
	return s.observeOpeningRun(ctx, actor, input, domain.AskedRun{Level: level}, false)
}

func (s *Service) observeOpeningRun(ctx context.Context, actor domain.Actor, input LaunchSessionInput, run domain.AskedRun, deferUnknownLevel bool) error {
	asked := domain.AskGesture(domain.StructureGestureLaunchSession, 0, actor)
	asked.Seat, asked.OpensThread, asked.Run, asked.DeferUnknownLevel = domain.SeatKey(strings.TrimSpace(input.Seat)), true, run, deferUnknownLevel
	return s.observeGesture(ctx, asked)
}

func (s *Service) observeLaunchBeforePreflights(ctx context.Context, actor domain.Actor, input LaunchSessionInput, prepared launchPrepared, rank int) error {
	deferred := shared.DeferObservation(ctx)
	var level domain.CognitiveLevel
	if rank > 0 {
		level = domain.CognitiveLevel(domain.LevelRoles[rank])
	}
	run := domain.AskedRun{Level: level}
	if !domain.IsToolOwnPick(prepared.sel.Model) {
		run = domain.AskedRun{
			Tool:   cmp.Or(prepared.normalizedTool, prepared.rawTool),
			Model:  prepared.sel.Model,
			Effort: strings.TrimSpace(input.Reasoning),
			Level:  level,
		}
	}
	if input.ThreadID == 0 && input.NewThread != nil {
		return s.observeOpeningRun(deferred, actor, input, run, true)
	}
	var entered *int64
	if input.ThreadID > 0 {
		tid := input.ThreadID
		entered = &tid
	} else if prepared.originThreadID > 0 {
		oid := prepared.originThreadID
		entered = &oid
	}
	return s.observeLaunchRun(deferred, actor, input, entered, run, true)
}

func (s *Service) observeRepeatedLaunch(ctx context.Context, failed domain.Action) error {
	if failed.RequesterSessionID == nil {
		return nil
	}
	return s.observeGesture(ctx, repeatedLaunch(domain.StructureGestureLaunchSession, failed))
}

func (s *Service) withRetryBounds(ctx context.Context, failed domain.Action) context.Context {
	return s.keepOwnerChoice(ctx, s.withSeatBounds(ctx, failed), failed)
}

func (s *Service) keepOwnerChoice(ctx, bounded context.Context, failed domain.Action) context.Context {
	params, _ := apiv3.DecodeActionParameters[apiv3.SpawnParameters](failed.Parameters)
	if params.HandoffID != nil {
		handoff, err := s.stores.Relief.GetHandoffByActionID(ctx, failed.ID)
		if err == nil && handoff.RequesterKind == domain.RequesterKindHuman && domain.HandoffNamedSetup(handoff.Parameters) {
			return ctx
		}
		return bounded
	}
	chosen := domain.CognitiveLevel(domain.ParseActionLaunchLevel(failed.Parameters))
	levels := shared.LevelBoundsIn(bounded)
	if failed.RequesterKind != domain.RequesterKindHuman || chosen == "" || !levels.IsBounded() || levels.Admits(chosen) {
		return bounded
	}
	return shared.WithLevelBounds(ctx, domain.SeatLevels{Lowest: chosen, Highest: chosen})
}

func (s *Service) withSeatBounds(ctx context.Context, failed domain.Action) context.Context {
	var levels domain.SeatLevels
	for _, sessionID := range replacedSessions(failed) {
		levels = shared.LevelBoundsOf(ctx, s.gestures, domain.AskSeatLevels(domain.RecordedActor{Session: sessionID}))
		if levels.IsBounded() {
			return shared.WithLevelBounds(ctx, levels)
		}
	}
	return shared.WithLevelBounds(ctx, shared.LevelBoundsOf(ctx, s.gestures, repeatedLaunch(domain.StructureGestureLaunchSession, failed)))
}

func replacedSessions(failed domain.Action) []int64 {
	params, _ := apiv3.DecodeActionParameters[apiv3.SpawnParameters](failed.Parameters)
	var sessions []int64
	for _, sessionID := range []*int64{failed.TargetSessionID, params.PredecessorSessionID, failed.ReplacesSessionID} {
		if id := deref(sessionID); id != 0 && !slices.Contains(sessions, id) {
			sessions = append(sessions, id)
		}
	}
	return sessions
}

func repeatedLaunch(kind domain.StructureGestureKind, failed domain.Action) domain.AskedGesture {
	asked := domain.AskedGesture{
		Kind: kind, By: domain.RecordedActor{Session: deref(failed.RequesterSessionID)}, Repeats: failed.ID,
		Run: domain.AskedRun{Level: domain.CognitiveLevel(domain.ParseActionLaunchLevel(failed.Parameters))},
	}
	if failed.RequesterAgentID != nil {
		asked.By.Agent = *failed.RequesterAgentID
	}
	if failed.OriginThreadID != nil {
		asked.Thread = *failed.OriginThreadID
	}
	return asked
}

func (s *Service) observeEffort(ctx context.Context, actor domain.Actor, session domain.SessionDetail, effort string) error {
	asked := domain.AskGesture(domain.StructureGestureChangeLevel, 0, actor)
	asked.Targets = []domain.RecordedActor{{Agent: session.AgentID, Session: session.ID}}
	asked.Run = domain.AskedRun{Tool: session.AgentType, Model: session.Model, Effort: effort}
	return s.observeGesture(ctx, asked)
}

func (s *Service) isWithinRetryBounds(ctx context.Context, actor domain.Actor, sel launchSelection) bool {
	levels := shared.LevelBoundsIn(ctx)
	if !levels.IsBounded() {
		return true
	}
	return levels.Admits(domain.CognitiveLevel(s.launchedLevel(ctx, actor, sel)))
}

func (s *Service) launchedLevel(ctx context.Context, actor domain.Actor, sel launchSelection) string {
	choices, legacy, err := s.accounts.LevelConfigOf(ctx, actor.UserID)
	if err != nil {
		return ""
	}
	return domain.ResolveSessionLevel(sel.Tool, sel.Model, sel.effort, choices, legacy)
}
