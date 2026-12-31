package handoff

// Explicit handoffs toward an exhausted or quota-paused subscription (#912),
// beside the suspension check of preparation.go.

import (
	"context"
	"fmt"
	"strings"

	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/domain"
)

// handoffNamesExplicitChoice reports whether a handoff request names its tool,
// its model or its subscription: only those are refused on an exhausted subscription, arbitration
// already avoids them.
func handoffNamesExplicitChoice(in RequestHandoffInput) bool {
	tool := strings.TrimSpace(in.Tool)
	if tool != "" && !strings.EqualFold(tool, "auto") {
		return true
	}
	return in.ToolAccountID > 0 || !domain.IsToolOwnPick(in.Model)
}

// handoffMadeByOdea reports whether the handoff is triggered by Odea itself
// (automatic handoff, warm hibernation, continuation): those launches are
// unchanged by #912.
func handoffMadeByOdea(in RequestHandoffInput) bool {
	trigger := strings.TrimSpace(in.TriggerKind)
	return in.KeepContinuation ||
		strings.EqualFold(trigger, domain.HandoffTriggerAuto) ||
		strings.EqualFold(trigger, domain.HandoffTriggerHibernate)
}

// checkHandoffNotExhausted refuses (#912) an explicit handoff — one that names
// its tool or model — toward a subscription with no credit left or paused for
// quota, unless the caller confirmed with confirm_exhausted. The outgoing
// session is left running. A read failure refuses too: like the suspension
// check, the guard must never be skipped silently.
func (s *Service) checkHandoffNotExhausted(ctx context.Context, sess domain.SessionDetail, in RequestHandoffInput, targetTool, finalModel string, accountID *int64) error {
	if !handoffNamesExplicitChoice(in) || handoffMadeByOdea(in) || in.ConfirmExhausted || accountID == nil {
		return nil
	}
	accounts, err := s.stores.ToolAccounts.ListToolAccountsByOwner(ctx, sess.OwnerUserID)
	if err != nil {
		return fmt.Errorf("list tool accounts for owner %d: %w", sess.OwnerUserID, err)
	}
	var acc *domain.ToolAccount
	for i := range accounts {
		if accounts[i].ID == *accountID {
			acc = &accounts[i]
			break
		}
	}
	if acc == nil {
		return nil
	}
	quotas, err := s.stores.Quotas.ListQuotasByOwner(ctx, sess.OwnerUserID)
	if err != nil {
		return fmt.Errorf("list quotas for owner %d: %w", sess.OwnerUserID, err)
	}
	if ref := domain.CheckAccountNotExhausted(*acc, targetTool, finalModel, quotas, s.clock.Now().UTC()); ref != nil {
		return ref
	}
	return nil
}

func (s *Service) applyHandoffZDRChoice(
	ctx context.Context,
	ownerUserID int64,
	targetRank int,
	project handoffProject,
	reqModel, targetTool, finalModel, finalReasoning, arbitratedProvider string,
	arbitratedAccountID *int64,
	setChoiceModel func(string),
) (string, string, string, *int64, error) {
	if reqModel != "" || !domain.NeedsZDRModel(project.marks, targetTool, finalModel, project.machine, project.accounts) {
		return finalModel, finalReasoning, arbitratedProvider, arbitratedAccountID, nil
	}
	pickRank := targetRank
	if pickRank == 0 {
		pickRank = domain.StandardRank
	}
	zdrChoice, pickErr := s.launches.PickForClient(ctx, orchestrationapp.ClientPick{
		OwnerUserID: ownerUserID, Rank: pickRank, Installations: orchestrationapp.InstallationsOfTool(project.machine, targetTool),
		Kind: "handoff", Project: project.marks, ToolNamed: true,
	})
	// A tool the project refuses is refused as such below.
	if pickErr != nil && domain.CheckProjectTool(project.marks, targetTool, project.machine, project.accounts) == nil {
		return "", "", "", nil, pickErr
	}
	if zdrChoice != nil {
		finalModel = zdrChoice.Model.ID
		finalReasoning = domain.ReconcileModelEffort(finalModel, finalReasoning)
		arbitratedProvider = strings.ToLower(strings.TrimSpace(zdrChoice.Model.Account))
		if zdrChoice.Model.ToolAccountID > 0 {
			id := zdrChoice.Model.ToolAccountID
			arbitratedAccountID = &id
		}
		setChoiceModel(finalModel)
	}
	return finalModel, finalReasoning, arbitratedProvider, arbitratedAccountID, nil
}

func buildHandoffLevelFallback(
	targetRank int,
	targetTool, finalModel, finalReasoning, reqReasoning string,
	levelChoices []domain.LevelModelChoice,
	levelLegacy []domain.UserLevelOverride,
	arbLevelReason string,
	choice *domain.HandoffChoice,
) (*domain.LevelFallback, *domain.HandoffChoice) {
	levelReason := arbLevelReason
	if levelReason == "" && reqReasoning != "" {
		levelReason = "effort " + reqReasoning + " was asked"
	}
	levelFallback := domain.NewLevelFallback(targetRank, targetTool, finalModel, finalReasoning, levelChoices, levelLegacy, levelReason)
	if choice == nil {
		choice = &domain.HandoffChoice{}
	}
	choice.Fallback = levelFallback
	return levelFallback, choice
}

func parseHandoffLaunchRequest(in RequestHandoffInput) (string, string, string, string, int, error) {
	rawReqTool := strings.TrimSpace(in.Tool)
	if strings.EqualFold(rawReqTool, "auto") {
		rawReqTool = ""
	}
	reqTool := domain.NormalizeToolAlias(rawReqTool)
	reqModel := strings.TrimSpace(in.Model)
	reqReasoning := strings.TrimSpace(in.Reasoning)
	reqLevel := strings.TrimSpace(in.Level)

	var targetRank int
	if reqLevel != "" {
		rank, refusal := domain.ParseLevel(reqLevel)
		if refusal != nil {
			return "", "", "", "", 0, refusal
		}
		targetRank = rank
	}
	return reqTool, reqModel, reqReasoning, reqLevel, targetRank, nil
}

func buildHandoffChoice(
	reqTool, reqModel, reqReasoning, reqLevel, currentTool, inheritedModel, inheritedReasoning string,
	arb handoffArbitrationResult,
) (targetTool string, toolChanged bool, choice *domain.HandoffChoice, finalModel, finalReasoning string) {
	targetTool = reqTool
	if targetTool == "" && arb.tool != "" {
		targetTool = arb.tool
	}
	if targetTool == "" {
		targetTool = currentTool
	}
	toolChanged = targetTool != "" && currentTool != "" && !strings.EqualFold(targetTool, currentTool)

	setChoice := func() *domain.HandoffChoice {
		if choice == nil {
			choice = &domain.HandoffChoice{}
		}
		return choice
	}
	if reqTool != "" || (toolChanged && arb.tool != "") {
		setChoice().Tool = targetTool
	}
	if reqModel != "" {
		m := reqModel
		setChoice().Model = &m
	} else if arb.model != "" {
		m := arb.model
		setChoice().Model = &m
	}
	if reqReasoning != "" {
		r := reqReasoning
		setChoice().Reasoning = &r
	} else if arb.effort != "" && reqModel == "" {
		r := arb.effort
		setChoice().Reasoning = &r
	}
	if reqLevel != "" {
		setChoice().Level = reqLevel
	}

	finalModel, finalReasoning = domain.ResolveSuccessorModelEffort(
		choice,
		inheritedModel,
		inheritedReasoning,
		toolChanged,
		targetTool,
	)
	return targetTool, toolChanged, choice, finalModel, finalReasoning
}

// handoffLevelKept is the level recorded on the successor. None when an effort
// or a model was asked without one: the model it gets may then be of another
// level, which its own model tells.
func handoffLevelKept(reqLevel, reqModel, reqReasoning, inheritedLevel string) string {
	if reqLevel == "" && reqModel == "" && reqReasoning == "" {
		return inheritedLevel
	}
	return reqLevel
}
