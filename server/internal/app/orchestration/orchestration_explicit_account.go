package orchestration

import (
	"context"
	"fmt"
	"strings"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func validateInstallationAccountInput(ai InstallationAccountInput, idx int, tool string) (string, string, error) {
	prov := strings.ToLower(strings.TrimSpace(ai.Provider))
	if prov == "" {
		prov = domain.ProviderOfTool(tool)
	}
	if prov == "" {
		return "", "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("accounts[%d].provider is required for tool %q.", idx, tool),
			"Provide a non-empty provider for each entry in accounts[].",
			apiv3.FieldProblem{Name: "accounts", Problem: "provider is required"},
		)
	}
	accType := strings.ToLower(strings.TrimSpace(ai.AccountType))
	if accType == "" {
		accType = domain.AccountTypeSubscription
	}
	if !domain.IsValidAccountType(accType) {
		return "", "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("accounts[%d].account_type %q is invalid.", idx, ai.AccountType),
			"Use subscription, api, or local.",
			apiv3.FieldProblem{Name: "accounts", Problem: "invalid account_type"},
		)
	}
	if accType == domain.AccountTypeAPI {
		if ref := domain.CheckAPIAccountDeclaration(ai.AccountKey, ai.AccountLabel); ref != nil {
			return "", "", ref
		}
	}
	if strings.TrimSpace(string(ai.BillingTier)) != "" && !domain.IsValidBillingTier(string(ai.BillingTier)) {
		return "", "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("accounts[%d].billing_tier %q is invalid.", idx, ai.BillingTier),
			"Use local, free, or paid.",
			apiv3.FieldProblem{Name: "accounts", Problem: "invalid billing_tier"},
		)
	}
	if ai.MaxSlots != nil && *ai.MaxSlots <= 0 {
		return "", "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("accounts[%d].max_slots must be positive.", idx),
			"Provide a positive integer for max_slots or omit it.",
			apiv3.FieldProblem{Name: "accounts", Problem: "max_slots must be positive"},
		)
	}
	if ai.AvailableSlots != nil && *ai.AvailableSlots < 0 {
		return "", "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("accounts[%d].available_slots must be non-negative.", idx),
			"Provide a non-negative integer for available_slots or omit it.",
			apiv3.FieldProblem{Name: "accounts", Problem: "available_slots must be non-negative"},
		)
	}
	if !domain.IsValidInstallationAccountStatus(ai.Status) {
		return "", "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("accounts[%d].status %q is invalid.", idx, ai.Status),
			"Use ready, busy, or offline.",
			apiv3.FieldProblem{Name: "accounts", Problem: "invalid status"},
		)
	}
	return prov, accType, nil
}

func findOwnerAccountByID(accounts []domain.ToolAccount, id int64) (domain.ToolAccount, bool) {
	for _, a := range accounts {
		if a.ID == id {
			return a, true
		}
	}
	return domain.ToolAccount{}, false
}

func declaredModelsForAccount(inst domain.Installation, accountID int64) []string {
	var ids []string
	for _, ia := range inst.Accounts {
		if ia.ToolAccountID == accountID {
			ids = append(ids, domain.ExtractDeclaredModelIDsFromArray(ia.Models)...)
		}
	}
	return ids
}

func (s *Service) launchPrepareExplicitAccount(
	ctx context.Context,
	refusalCtx launchRefusalContext,
	mach domain.Machine,
	snap launchMachineSnapshot,
	sel launchSelection,
) (launchSelection, error) {
	accID := *sel.AccountID
	acc, ok := findOwnerAccountByID(snap.ownerAccounts, accID)
	if !ok {
		ref := domain.ExplicitAccountNotFoundRefusal(accID)
		s.notifyLaunchRefusal(ctx, refusalCtx, sel, ref)
		return sel, ref
	}
	if sel.Provider == "" {
		sel.Provider = strings.ToLower(strings.TrimSpace(acc.Provider))
	}
	if !domain.IsAccountExplicitOnly(acc) {
		return sel, nil
	}
	if ref := domain.CheckExplicitAccountLaunch(acc, mach.Name, sel.Tool, sel.Model, nil, s.clock.Now().UTC()); ref != nil {
		s.notifyLaunchRefusal(ctx, refusalCtx, sel, ref)
		return sel, ref
	}
	var targetInst *domain.Installation
	for i := range snap.available {
		inst := &snap.available[i]
		if sel.Tool != "" && !strings.EqualFold(inst.Tool, sel.Tool) &&
			!strings.EqualFold(domain.NormalizeToolAlias(inst.Tool), sel.Tool) {
			continue
		}
		if domain.InstallationBindsAccount(*inst, accID) {
			targetInst = inst
			break
		}
	}
	if targetInst == nil {
		ref := domain.ExplicitAccountNotBoundRefusal(acc, mach.Name, sel.Tool)
		s.notifyLaunchRefusal(ctx, refusalCtx, sel, ref)
		return sel, ref
	}
	ref, err := s.checkAccountAccess(ctx, acc, *targetInst, mach.ID, mach.Name)
	if err != nil {
		return sel, err
	}
	if ref != nil {
		s.notifyLaunchRefusal(ctx, refusalCtx, sel, ref)
		return sel, ref
	}
	if sel.Tool == "" {
		sel.Tool = targetInst.Tool
		id := targetInst.ID
		sel.InstallationID = &id
	}
	if domain.IsToolOwnPick(sel.Model) {
		ref := domain.ExplicitAccountModelRequiredRefusal(acc, mach.Name, sel.Tool, declaredModelsForAccount(*targetInst, accID))
		s.notifyLaunchRefusal(ctx, refusalCtx, sel, ref)
		return sel, ref
	}
	return sel, nil
}

func (s *Service) wakeExplicitAPIAccountSetup(
	ctx context.Context,
	sess domain.SessionDetail,
	handoffParams handoffParameters,
) (preparedHandoff, bool, error) {
	if sess.ToolAccountID == nil || *sess.ToolAccountID <= 0 || sess.OwnerUserID <= 0 {
		return preparedHandoff{}, false, nil
	}
	accounts, err := s.stores.ToolAccounts.ListToolAccountsByOwner(ctx, sess.OwnerUserID)
	if err != nil {
		return preparedHandoff{}, true, domain.ReadFailed(fmt.Errorf("list tool accounts for owner %d: %w", sess.OwnerUserID, err))
	}
	acc, ok := findOwnerAccountByID(accounts, *sess.ToolAccountID)
	if !ok {
		return preparedHandoff{}, true, fmt.Errorf("explicit tool account %d missing for session %d: %w", *sess.ToolAccountID, sess.ID, domain.ErrConflict)
	}
	if !domain.IsAccountExplicitOnly(acc) {
		return preparedHandoff{}, false, nil
	}
	tool := strings.TrimSpace(handoffParams.Tool)
	model := strings.TrimSpace(handoffParams.Model)
	reasoning := strings.TrimSpace(handoffParams.Reasoning)
	inheritedModel, inheritedReasoning, inheritedLevel, depth, previous, err := s.inheritedSetup(ctx, sess)
	if err != nil {
		return preparedHandoff{}, true, err
	}
	if tool == "" {
		tool = domain.InferSessionTool(sess.Adapter, sess.AgentType)
	}
	if model == "" {
		model = inheritedModel
	}
	if reasoning == "" {
		reasoning = inheritedReasoning
	}
	wakeLevel, err := s.wakeLevelForHandoff(ctx, sess, tool, model, reasoning, handoffParams.Level)
	if err != nil {
		return preparedHandoff{}, true, err
	}
	if wakeLevel == "" {
		wakeLevel = inheritedLevel
	}
	quotas, err := s.stores.Quotas.ListQuotasByOwner(ctx, sess.OwnerUserID)
	if err != nil {
		return preparedHandoff{}, true, domain.ReadFailed(fmt.Errorf("list quotas for owner %d: %w", sess.OwnerUserID, err))
	}
	if ref := domain.CheckExplicitAccountLaunch(acc, sess.MachineName, tool, model, quotas, s.clock.Now().UTC()); ref != nil {
		return preparedHandoff{}, true, fmt.Errorf("%s: %w", ref.Why, domain.ErrConflict)
	}
	insts, err := s.stores.Installations.ListInstallationsByMachine(ctx, sess.MachineID)
	if err != nil {
		return preparedHandoff{}, true, domain.ReadFailed(fmt.Errorf("list installations for machine %d: %w", sess.MachineID, err))
	}
	targetInst := boundInstallation(insts, tool, acc.ID)
	if targetInst == nil {
		return preparedHandoff{}, true, fmt.Errorf("API-key subscription %d not bound to %s on %q: %w", acc.ID, tool, sess.MachineName, domain.ErrConflict)
	}
	if ref, err := s.checkAccountAccess(ctx, acc, *targetInst, sess.MachineID, sess.MachineName); err != nil {
		return preparedHandoff{}, true, err
	} else if ref != nil {
		return preparedHandoff{}, true, fmt.Errorf("%s: %w", ref.Why, domain.ErrConflict)
	}
	if err := s.checkHandoffToolNotSuspended(ctx, sess, tool); err != nil {
		return preparedHandoff{}, true, err
	}
	opActor := domain.Actor{Kind: domain.ActorOperator, UserID: sess.OwnerUserID}
	if err := s.checkHandoffRepositoryApproved(ctx, opActor, sess, tool); err != nil {
		return preparedHandoff{}, true, err
	}
	accID := acc.ID
	inherited := promptCacheSelectionOf(previous.PromptCacheTTL, previous.PromptCacheOrigin)
	if handoffParams.PromptCacheOrigin == apiv3.PromptCacheOriginSession {
		inherited = promptCacheSelectionOf(handoffParams.PromptCacheTTL, handoffParams.PromptCacheOrigin)
	}
	cache, _ := domain.ActiveModelCatalog().ResolveHandoffPromptCacheTTL(
		tool, acc.Provider, domain.ToolAccountType(acc.Type), reprepareCacheRequest(handoffParams.PromptCacheTTL), inherited, acc.PromptCacheTTL,
	)
	prep := preparedHandoff{
		Tool:              tool,
		Model:             model,
		Reasoning:         reasoning,
		Level:             wakeLevel,
		Isolation:         domain.IsolationForSuccessor(previous.Isolation, tool, false),
		PromptCacheTTL:    string(cache.TTL),
		PromptCacheOrigin: cache.Origin,
		CurrentTool:       tool,
		CurrentModel:      model,
		CurrentEffort:     reasoning,
		Depth:             depth,
		Provider:          strings.ToLower(strings.TrimSpace(acc.Provider)),
		TargetInstID:      &targetInst.ID,
		TargetAccountID:   &accID,
		LaunchChoice:      domain.ChoiceOf(handoffParams.Choice),
		LevelFallback:     handoffParams.levelFallback(),
	}
	return prep, true, nil
}
