package ui

import (
	"context"
	"errors"
	"strings"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

type AttachToolAccountResult struct {
	AccountID       int64
	TargetAccountID int64
	Machine         string
}

func actorDecider(actor domain.Actor) string {
	if actor.UserLogin != "" {
		return actor.UserLogin
	}
	return "operator"
}

func choiceState(enabled bool) string {
	if enabled {
		return "confirmed"
	}
	return "excluded"
}

// AttachToolAccount aliases a source tool account onto a distinct target account
// owned by the same operator and using the same provider.
func (s *Service) AttachToolAccount(ctx context.Context, actor domain.Actor, accountID, targetID int64) (AttachToolAccountResult, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return AttachToolAccountResult{}, err
	}
	if targetID <= 0 || targetID == accountID {
		return AttachToolAccountResult{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"A distinct target account ID is required in 'to'.",
			"Provide a valid target account ID.",
		)
	}
	srcKey, srcProvider, err := s.stores.ToolAccountActions.GetToolAccountKeyAndProvider(ctx, accountID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return AttachToolAccountResult{}, domain.NotFound(apiv3.CodeNotFound, "Source tool account not found.", "Verify account_id.")
		}
		return AttachToolAccountResult{}, err
	}
	dstProvider, err := s.stores.ToolAccountActions.GetToolAccountProvider(ctx, targetID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return AttachToolAccountResult{}, domain.NotFound(apiv3.CodeNotFound, "Target tool account not found.", "Verify 'to'.")
		}
		return AttachToolAccountResult{}, err
	}
	if srcProvider != dstProvider {
		return AttachToolAccountResult{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Cannot attach accounts from different providers.",
			"Choose a target account with the same provider.",
		)
	}
	machineName, err := s.stores.ToolAccountActions.AttachToolAccountAlias(ctx, uiports.AttachToolAccountParams{
		OwnerUserID:     userID,
		SourceAccountID: accountID,
		SourceKey:       srcKey,
		TargetAccountID: targetID,
		SetAt:           s.clock.Now().UTC(),
		SetByUser:       actorDecider(actor),
	})
	if err != nil {
		return AttachToolAccountResult{}, err
	}
	return AttachToolAccountResult{
		AccountID:       accountID,
		TargetAccountID: targetID,
		Machine:         machineName,
	}, nil
}

func (s *Service) DetachToolAccount(ctx context.Context, actor domain.Actor, accountID int64, machine string) (string, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return "", err
	}
	mach := strings.TrimSpace(machine)
	if mach == "" {
		return "", domain.InvalidInput(apiv3.CodeInvalidField, "machine is required.", "Provide the machine name.")
	}
	if err := s.stores.ToolAccountActions.DetachToolAccountAlias(ctx, userID, accountID, mach); err != nil {
		return "", err
	}
	return mach, nil
}

func (s *Service) SetToolAccountPreferredTool(ctx context.Context, actor domain.Actor, accountID int64, rawTool string) (string, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return "", err
	}
	normTool := domain.NormalizeToolAlias(strings.TrimSpace(rawTool))
	if normTool != "" && len(normTool) > 40 {
		return "", domain.InvalidInput(apiv3.CodeInvalidField, "preferred_tool must be at most 40 characters.", "Provide a valid tool name.")
	}
	if _, err := s.checkPreferredTool(ctx, userID, accountID, normTool); err != nil {
		return "", err
	}
	if err := s.stores.ToolAccountPrefs.UpdateToolAccountPreferredTool(ctx, accountID, userID, normTool); err != nil {
		return "", err
	}
	return normTool, nil
}

func (s *Service) checkPreferredTool(ctx context.Context, userID, accountID int64, normTool string) (string, error) {
	candidate, err := s.stores.ToolAccountPrefs.GetToolAccountCandidate(ctx, accountID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return "", domain.NotFound(apiv3.CodeNotFound, "Tool account not found.", "Verify account_id.")
		}
		return "", err
	}
	if normTool != "" {
		fact, err := s.toolParallelAccounts(ctx, userID, normTool)
		if err != nil {
			return "", err
		}
		existing, err := s.stores.ToolAccountPrefs.ListParallelToolAccounts(ctx, userID, accountID, normTool)
		if err != nil {
			return "", err
		}
		if ref := domain.CheckParallelAccountAssignment(normTool, fact, existing, candidate); ref != nil {
			return "", ref
		}
	}
	return normTool, nil
}

// SetToolAccountPromptCacheTTL updates or clears a tool account's default
// prompt cache lifetime, validated strictly against the model catalog.
func (s *Service) SetToolAccountPromptCacheTTL(ctx context.Context, actor domain.Actor, accountID int64, rawTTL string) (domain.CacheWriteTTL, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return "", err
	}
	choice, err := s.checkPromptCacheTTL(ctx, userID, accountID, rawTTL)
	if err != nil {
		return "", err
	}
	if err := s.stores.ToolAccountCacheTTL.UpdateToolAccountPromptCacheTTL(ctx, accountID, userID, string(choice)); err != nil {
		return "", err
	}
	return choice, nil
}

func (s *Service) checkPromptCacheTTL(ctx context.Context, userID, accountID int64, rawTTL string) (domain.CacheWriteTTL, error) {
	candidate, err := s.stores.ToolAccountPrefs.GetToolAccountCandidate(ctx, accountID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return "", domain.NotFound(apiv3.CodeNotFound, "Tool account not found.", "Verify account_id.")
		}
		return "", err
	}
	var connectedTools []string
	if strings.TrimSpace(rawTTL) != "" && strings.TrimSpace(candidate.PreferredTool) == "" && s.stores.ToolAccountCacheTTL != nil {
		connectedTools, err = s.stores.ToolAccountCacheTTL.ListToolAccountConnectedTools(ctx, accountID, userID)
		if err != nil {
			return "", err
		}
	}
	choice, ref := domain.ActiveModelCatalog().CheckSubscriptionPromptCacheChoice(
		candidate.Provider,
		domain.ToolAccountType(candidate.Type),
		candidate.PreferredTool,
		connectedTools,
		rawTTL,
	)
	if ref != nil {
		return "", ref
	}
	return choice, nil
}

func (s *Service) SetToolAccountKeyTerms(ctx context.Context, actor domain.Actor, accountID int64, terms domain.KeyTerms) error {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return err
	}
	candidate, err := s.stores.ToolAccountPrefs.GetToolAccountCandidate(ctx, accountID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.NotFound(apiv3.CodeNotFound, "Tool account not found.", "Verify account_id.")
		}
		return err
	}
	if ref := domain.CheckKeyTerms(candidate, terms); ref != nil {
		return ref
	}
	return s.stores.ToolAccountPrefs.SetToolAccountKeyTerms(ctx, accountID, userID, terms)
}

// toolParallelAccounts reads what the connectors of the user's installations of
// normTool declared about running several accounts at once.
func (s *Service) toolParallelAccounts(ctx context.Context, userID int64, normTool string) (domain.ParallelAccountsFact, error) {
	rows, err := s.stores.Launch.ListLaunchInstallations(ctx, userID)
	if err != nil {
		return domain.ParallelAccountsUnknown, err
	}
	var facts []domain.ParallelAccountsFact
	for _, row := range rows {
		if domain.NormalizeToolAlias(row.Installation.Tool) == normTool {
			facts = append(facts, domain.ParallelAccountsOfInstallation(row.Installation))
		}
	}
	return domain.CombineParallelAccounts(facts), nil
}

func (s *Service) SetToolAccountBillingTier(ctx context.Context, actor domain.Actor, accountID int64, nextOverride domain.BillingTier) (uiports.SetToolAccountBillingTierResult, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return uiports.SetToolAccountBillingTierResult{}, err
	}
	res, err := s.stores.ToolAccountPrefs.SetToolAccountBillingTier(ctx, uiports.SetToolAccountBillingTierParams{
		OwnerUserID:  userID,
		AccountID:    accountID,
		NextOverride: nextOverride,
		Now:          s.clock.Now().UTC(),
	})
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return uiports.SetToolAccountBillingTierResult{}, domain.NotFound(apiv3.CodeNotFound, "Tool account not found.", "Verify account_id.")
		}
		return uiports.SetToolAccountBillingTierResult{}, err
	}
	return res, nil
}

func (s *Service) EndToolAccount(ctx context.Context, actor domain.Actor, accountID int64) (uiports.EndToolAccountResult, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return uiports.EndToolAccountResult{}, err
	}
	res, err := s.stores.ToolAccountActions.EndToolAccount(ctx, uiports.EndToolAccountParams{
		OwnerUserID: userID,
		AccountID:   accountID,
		EndedAt:     s.clock.Now().UTC(),
		EndedBy:     actorDecider(actor),
	})
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return uiports.EndToolAccountResult{}, domain.NotFound(apiv3.CodeNotFound, "Tool account not found.", "Verify account_id.")
		}
		return uiports.EndToolAccountResult{}, err
	}
	return res, nil
}
