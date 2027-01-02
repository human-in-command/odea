package handoff

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type boundedSetup struct {
	from, to, current domain.CognitiveLevel
	levels            domain.SeatLevels
	isUnread          bool
}

func (bounded boundedSetup) isActive() bool { return bounded.isUnread || bounded.levels.IsBounded() }

type handoffWait struct {
	bounded  boundedSetup
	setup    handoffAsked
	prep     preparedHandoff
	isChosen bool
}

func (waiting handoffWait) insteadOf(err error) (preparedHandoff, error) {
	var refusal *domain.Refusal
	if !waiting.bounded.isActive() || !errors.As(err, &refusal) || refusal.Code == apiv3.CodeInvalidField {
		return preparedHandoff{}, err
	}
	_, outside := waiting.bounded.check(waiting.prep.Tool, waiting.prep.Model, waiting.prep.Reasoning, waiting.setup, nil)
	if outside == nil && waiting.isChosen {
		return preparedHandoff{}, err
	}
	if waiting.bounded.isUnread {
		return waiting.prep, unreadLevelsRefusal("The levels of the seat of this session could not be read.")
	}
	return waiting.prep, outsideRefusal("No model within the levels of the seat of this session is available.")
}

func outsideRefusal(why string) error {
	refusal := domain.Conflict(apiv3.CodeStructureRefuses, why, "The handoff waits until a subscription with such a model is available.")
	refusal.Cause = domain.ErrOutsideLevels
	return refusal
}

func unreadLevelsRefusal(why string) error {
	refusal := domain.Conflict(apiv3.CodeStructureRefuses, why, "The handoff waits until the levels of its seat can be read.")
	refusal.Cause = errors.Join(domain.ErrOutsideLevels, domain.ErrLevelsUnread)
	return refusal
}

func (bounded boundedSetup) moved() bool { return !bounded.isUnread && bounded.from != bounded.to }

func (bounded boundedSetup) check(tool, model, effort string, asked handoffAsked, found *domain.LevelFallback) (*domain.LevelFallback, error) {
	if bounded.isUnread {
		return nil, unreadLevelsRefusal("The levels of the seat of this session could not be read.")
	}
	if !bounded.levels.IsBounded() {
		return found, nil
	}
	requested := cmp.Or(string(bounded.from), "unknown")
	got := domain.CognitiveLevel(domain.ResolveSessionLevel(tool, model, effort, asked.choices, asked.legacy))
	if got == "" && asked.isModelOfSession(tool, model) {
		return &domain.LevelFallback{Requested: requested, Obtained: "unknown", Reason: "The level of the model of this session is unknown: it is kept."}, nil
	}
	isRise := got == domain.CognitiveLevelMax && bounded.from != domain.CognitiveLevelMax && bounded.current != domain.CognitiveLevelMax
	if got == "" || isRise || (got != bounded.to && !bounded.levels.Admits(got)) {
		return nil, outsideRefusal("No model within the levels of the seat of this session is available.")
	}
	if got == bounded.from {
		return found, nil
	}
	allowed := fmt.Sprintf("%q at most", bounded.levels.Highest)
	if bounded.levels.Lowest != "" {
		allowed = fmt.Sprintf("between %q and %q", bounded.levels.Lowest, bounded.levels.Highest)
	}
	reason := "The seat of this session allows a level " + allowed + "."
	if found != nil && got != bounded.to {
		reason += " " + found.Reason
	}
	return &domain.LevelFallback{Requested: requested, Obtained: string(got), Reason: reason}, nil
}

func (asked handoffAsked) isModelOfSession(tool, model string) bool {
	return strings.EqualFold(tool, asked.tool) && domain.CanonicalModelID(model) == domain.CanonicalModelID(asked.model)
}

func (s *Service) seatBounds(ctx context.Context, sess domain.SessionDetail) (domain.SeatLevels, error) {
	return shared.ReadLevelBoundsOf(ctx, s.gestures, domain.AskSeatLevels(domain.RecordedActor{Agent: sess.AgentID, Session: sess.ID}))
}

func stopsPreparation(err error) bool {
	return errors.Is(err, domain.ErrUnavailable) || errors.Is(err, domain.ErrOutsideLevels)
}

type handoffAsked struct {
	tool, model, effort, level      string
	reqTool, reqModel, reqReasoning string
	rank                            int
	choices                         []domain.LevelModelChoice
	legacy                          []domain.UserLevelOverride
}

func (asked handoffAsked) cognitiveLevel() domain.CognitiveLevel {
	if asked.reqModel != "" || asked.reqReasoning != "" {
		return domain.CognitiveLevel(domain.ResolveSessionLevel(cmp.Or(asked.reqTool, asked.tool),
			cmp.Or(asked.reqModel, asked.model), cmp.Or(asked.reqReasoning, asked.effort), asked.choices, asked.legacy))
	}
	rank := domain.SuccessorRank(asked.rank, asked.level, asked.tool, asked.model, asked.effort, asked.choices, asked.legacy)
	return domain.CognitiveLevel(domain.LevelRoles[rank])
}

func (s *Service) boundHandoff(ctx context.Context, sess domain.SessionDetail, ownerChose bool, asked handoffAsked) (context.Context, boundedSetup) {
	if ownerChose {
		return ctx, boundedSetup{}
	}
	levels, err := s.seatBounds(ctx, sess)
	if err != nil {
		return ctx, boundedSetup{isUnread: true}
	}
	if !levels.IsBounded() {
		return ctx, boundedSetup{}
	}
	from := asked.cognitiveLevel()
	kept := handoffAsked{tool: asked.tool, model: asked.model, effort: asked.effort, level: asked.level, choices: asked.choices, legacy: asked.legacy}.cognitiveLevel()
	target := levels.Within(from)
	switch {
	case from == "" && kept == "" && asked.isModelOfSession(cmp.Or(asked.reqTool, asked.tool), cmp.Or(asked.reqModel, asked.model)):
		target = from
	case from == "":
		target = levels.Within(cmp.Or(kept, domain.CognitiveLevelStandard))
	case target == from && !levels.Admits(from) && kept != "":
		target = kept
	}
	if target != "" && !levels.Admits(target) {
		levels.Lowest = target
	}
	return shared.WithLevelBounds(ctx, levels), boundedSetup{from: from, to: target, current: kept, levels: levels}
}
