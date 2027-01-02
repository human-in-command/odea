package launch

import (
	"context"
	"strings"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func outsideSeatLevelsRefusal() *domain.Refusal {
	ref := domain.Conflict(
		apiv3.CodeStructureRefuses,
		"No model within the levels of the seat is available.",
		"Make a subscription with a model of the seat's level available.",
	)
	ref.Cause = domain.ErrOutsideLevels
	return ref
}

func (s *Service) LaunchSeatReinforcement(ctx context.Context, request domain.ReinforcementLaunchRequest) (int64, error) {
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: request.OwnerUserID}
	in := LaunchSessionInput{
		Machine: request.Target.MachineName,
		Level:   string(request.Level),
		Role:    strings.TrimSpace(request.Role),
		Brief:   strings.TrimSpace(request.Brief),
		Repo:    request.Target.Repo,
		CWD:     request.Target.CWD,
		Confirm: true,
		Seat:    string(request.Seat),
		CrewID:  request.CrewID,
	}
	prepared := launchPrepared{
		machineName: strings.TrimSpace(in.Machine),
	}
	rc := launchRefusalContext{
		role:        in.Role,
		machineName: prepared.machineName,
	}
	boundedCtx := ctx
	if request.Levels.IsBounded() {
		boundedCtx = shared.WithLevelBounds(ctx, request.Levels)
	}
	plan, err := s.planLaunch(boundedCtx, actor, in, prepared, rc, nil)
	if err != nil {
		return 0, err
	}
	if request.Levels.IsBounded() && !request.Levels.Admits(plan.finalized.level) {
		return 0, outsideSeatLevelsRefusal()
	}
	now := s.clock.Now().UTC()
	reinforcement := request.Reinforcement
	input := launchCreationInputFor(
		actor.UserID, actor, in, plan.mach, 0, false, false, nil,
		plan.finalized.sel, plan.rank, plan.finalized.levelFallback, plan.finalized.warning,
		plan.finalized.resolvedRepo, plan.finalized.resolvedCWD, 0, plan.finalized.approvedBy,
		nil, "", plan.snap.ownerAccounts, now,
	)
	input.level = plan.finalized.level
	input.confirmMajor = plan.finalized.confirmMajor
	input.reinforcement = &reinforcement
	result, err := s.persistLaunchAction(ctx, input)
	if err != nil {
		return 0, err
	}
	s.publishMachineWake(ctx, plan.mach.ID, domain.LiveActionRequested{
		ActionID: result.action.ID,
		Type:     result.action.Type,
	})
	return result.action.ID, nil
}
