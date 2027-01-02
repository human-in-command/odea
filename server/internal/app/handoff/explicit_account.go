package handoff

import (
	"context"
	"fmt"
	"strings"

	toolaccountsapp "odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (s *Service) wakeExplicitAPIAccountSetup(
	ctx context.Context,
	sess domain.SessionDetail,
	handoffParams handoffParameters,
	hasHandoffNote bool,
) (preparedHandoff, bool, error) {
	if sess.ToolAccountID == nil || *sess.ToolAccountID <= 0 || sess.OwnerUserID <= 0 {
		return preparedHandoff{}, false, nil
	}
	accounts, err := s.stores.ToolAccounts.ListToolAccountsByOwner(ctx, sess.OwnerUserID)
	if err != nil {
		return preparedHandoff{}, true, domain.ReadFailed(fmt.Errorf("list tool accounts for owner %d: %w", sess.OwnerUserID, err))
	}
	acc, ok := toolaccountsapp.FindOwnerAccountByID(accounts, *sess.ToolAccountID)
	if !ok {
		return preparedHandoff{}, true, fmt.Errorf("explicit tool account %d missing for session %d: %w", *sess.ToolAccountID, sess.ID, domain.ErrConflict)
	}
	if domain.IsAutoPickableAccount(acc) {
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
		if ref.Code == apiv3.CodeAccountExhausted {
			opActor := domain.Actor{Kind: domain.ActorOperator, UserID: sess.OwnerUserID}
			if appErr := s.checkHandoffRepositoryApproved(ctx, opActor, sess, tool); appErr != nil {
				return preparedHandoff{}, true, appErr
			}
			return preparedHandoff{}, true, &domain.WakeWaitError{Cause: domain.WakeWaitNoCredit, Detail: ref.Why, Err: ref}
		}
		return preparedHandoff{}, true, fmt.Errorf("%s: %w", ref.Why, domain.ErrConflict)
	}
	insts, err := s.stores.Installations.ListInstallationsByMachine(ctx, sess.MachineID)
	if err != nil {
		return preparedHandoff{}, true, domain.ReadFailed(fmt.Errorf("list installations for machine %d: %w", sess.MachineID, err))
	}
	targetInst := toolaccountsapp.BoundInstallation(insts, tool, acc.ID)
	if targetInst == nil {
		return preparedHandoff{}, true, fmt.Errorf("API-key subscription %d not bound to %s on %q: %w", acc.ID, tool, sess.MachineName, domain.ErrConflict)
	}
	sameTool := strings.EqualFold(domain.NormalizeToolAlias(tool), domain.NormalizeToolAlias(domain.InferSessionTool(sess.Adapter, sess.AgentType)))
	wakeMajorDec, wakeMajorRef := domain.ResolveHibernationWakeMajor(sess.ToolVersionMajor, sameTool, hasHandoffNote, *targetInst, sess.MachineName)
	if wakeMajorRef != nil {
		return preparedHandoff{}, true, fmt.Errorf("%s: %w", wakeMajorRef.Why, domain.ErrConflict)
	}
	if ref, err := s.accounts.CheckAccountAccess(ctx, acc, *targetInst, sess.MachineID, sess.MachineName); err != nil {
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
		TargetMajor:       wakeMajorDec.TargetMajor,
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

func (s *Service) boundedKeptSetup(ctx context.Context, sess domain.SessionDetail, claimed domain.Handoff, handoffParams handoffParameters, prep preparedHandoff) (preparedHandoff, error) {
	if handoffParams.ownerChose(claimed) {
		return prep, nil
	}
	model, reasoning, level, _, _, err := s.inheritedSetup(ctx, sess)
	if err != nil {
		return preparedHandoff{}, err
	}
	choices, legacy, err := s.accounts.LevelConfigOf(ctx, sess.OwnerUserID)
	if err != nil {
		return preparedHandoff{}, err
	}
	setup := handoffAsked{tool: domain.InferSessionTool(sess.Adapter, sess.AgentType), model: model, effort: reasoning, level: level, choices: choices, legacy: legacy}
	_, bounded := s.boundHandoff(ctx, sess, false, setup)
	prep.LevelFallback, err = bounded.check(prep.Tool, prep.Model, prep.Reasoning, setup, prep.LevelFallback)
	return prep, err
}
