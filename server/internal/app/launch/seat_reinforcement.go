package launch

import (
	"cmp"
	"context"
	"fmt"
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
	levels, ok := request.Levels.WithoutMax()
	if !ok {
		return 0, outsideSeatLevelsRefusal()
	}
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: request.OwnerUserID}
	level := request.Level
	if level == domain.CognitiveLevelMax {
		level = levels.Within(domain.CognitiveLevelExpert)
	}
	launchInput := LaunchSessionInput{
		Machine: request.Target.MachineName,
		Level:   string(level),
		Role:    strings.TrimSpace(request.Role),
		Brief:   strings.TrimSpace(request.Brief),
		Repo:    request.Target.Repo,
		CWD:     request.Target.CWD,
		Confirm: true,
		Seat:    string(request.Seat),
		CrewID:  request.CrewID,
	}
	prepared := launchPrepared{
		machineName: strings.TrimSpace(launchInput.Machine),
	}
	refusalCtx := launchRefusalContext{
		role:        launchInput.Role,
		machineName: prepared.machineName,
	}
	boundedCtx := shared.WithLevelBounds(ctx, levels)
	plan, err := s.planLaunch(boundedCtx, actor, launchInput, prepared, refusalCtx, nil)
	if err != nil {
		return 0, err
	}
	if plan.finalized.level == domain.CognitiveLevelMax ||
		plan.finalized.finalModelRank >= domain.MaxRank ||
		plan.finalized.unknownModel != "" ||
		!levels.Admits(plan.finalized.level) {
		return 0, outsideSeatLevelsRefusal()
	}
	if !hasReinforcementRepository(request.Target.Repo, request.Target.CWD, plan.snap.installations, plan.finalized.sel.InstallationID, plan.snap.choices) {
		repoLabel := cmp.Or(strings.TrimSpace(request.Target.Repo), strings.TrimSpace(request.Target.CWD))
		return 0, domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("Repository %q is not declared on machine %q.", repoLabel, plan.mach.Name),
			"Choose a machine that declares this repository.",
			apiv3.FieldProblem{Name: "repo", Problem: "not declared on target machine"},
		)
	}
	now := s.clock.Now().UTC()
	reinforcement := request.Reinforcement
	input := launchCreationInputFor(
		actor.UserID, actor, launchInput, plan.mach, 0, false, false, nil,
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

func resolveDeclaredLaunchRepository(
	rawRepo string,
	installations []domain.Installation,
	targetInstID *int64,
	choices []domain.InventoryChoice,
) (string, string, bool) {
	trimmed := strings.TrimSpace(rawRepo)
	if trimmed == "" {
		return "", "", false
	}
	ordered := orderedDeclaredRepos(installations, targetInstID)
	if name, ok := matchDeclaredRepoByName(ordered, trimmed); ok {
		return name, "", true
	}
	if name, repoPath, ok := matchDeclaredRepoByPath(ordered, trimmed); ok {
		return name, repoPath, true
	}
	confirmedPaths := confirmedRepositoryPaths(choices)
	if repoPath, ok := matchConfirmedRepoPath(confirmedPaths, trimmed); ok {
		return "", repoPath, true
	}
	return "", "", false
}

func hasReinforcementRepository(
	repo, cwd string,
	installations []domain.Installation,
	targetInstID *int64,
	choices []domain.InventoryChoice,
) bool {
	cleanRepo := strings.TrimSpace(repo)
	cleanCWD := strings.TrimSpace(cwd)
	if cleanRepo == "" && cleanCWD == "" {
		return false
	}
	if cleanRepo != "" {
		if _, _, matched := resolveDeclaredLaunchRepository(cleanRepo, installations, targetInstID, choices); matched {
			return true
		}
	}
	if cleanCWD != "" {
		if _, _, matched := resolveDeclaredLaunchRepository(cleanCWD, installations, targetInstID, choices); matched {
			return true
		}
	}
	return false
}
