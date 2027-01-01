package ui

import (
	"context"
	"slices"
	"strings"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (s *Service) CheckSubscriptionSetting(ctx context.Context, ownerUserID, accountID int64, setting apiv3.SubscriptionSetting, value string) (current, asked string, err error) {
	accounts, err := s.stores.ToolAccountModes.ListToolAccountsByOwner(ctx, ownerUserID)
	if err != nil {
		return "", "", err
	}
	found := slices.IndexFunc(accounts, func(account domain.ToolAccount) bool { return account.ID == accountID })
	if found < 0 {
		return "", "", domain.NotFound(apiv3.CodeNotFound, "Tool account not found.", "Name a subscription of your owner: odea machines.")
	}
	account := accounts[found]
	asked = strings.ToLower(strings.TrimSpace(value))
	switch setting {
	case apiv3.SubscriptionSettingMode:
		if !apiv3.SubscriptionMode(asked).Valid() {
			return "", "", domain.InvalidInput(apiv3.CodeInvalidField, "mode is not valid.", "Send auto, manual or suspended.")
		}
		quotas, err := s.stores.ToolAccountModes.ListQuotasByOwner(ctx, ownerUserID)
		if err != nil {
			return "", "", err
		}
		facts := domain.SubscriptionModeFacts{Account: account, Quotas: quotas, Now: s.clock.Now().UTC()}
		return string(facts.Mode()), asked, nil
	case apiv3.SubscriptionSettingPreferredTool:
		return s.checkProposedTool(ctx, ownerUserID, account, asked)
	case apiv3.SubscriptionSettingPromptCacheTTL:
		if asked != domain.SettingDefaultCacheTTL {
			if _, err := s.checkPromptCacheTTL(ctx, ownerUserID, accountID, asked); err != nil {
				return "", "", err
			}
		}
		current = string(account.PromptCacheTTL)
		if current == "" {
			current = domain.SettingDefaultCacheTTL
		}
		return current, asked, nil
	case apiv3.SubscriptionSettingCreditPerMonth, apiv3.SubscriptionSettingCreditRenewsOn:
		current, asked, _, ref := domain.ProposedKeyCredit(account, setting, asked)
		if ref != nil {
			return "", "", ref
		}
		return current, asked, nil
	}
	return "", "", domain.InvalidInput(apiv3.CodeInvalidField, "setting is not valid.", "Send mode, preferred_tool, prompt_cache_ttl, credit_per_month_usd or credit_renews_on.")
}

func (s *Service) checkProposedTool(ctx context.Context, ownerUserID int64, account domain.ToolAccount, asked string) (current, normalized string, err error) {
	current = domain.NormalizeToolAlias(account.PreferredTool)
	if current == "" {
		current = domain.SettingNoPreferredTool
	}
	if asked == domain.SettingNoPreferredTool {
		return current, asked, nil
	}
	normalized = domain.NormalizeToolAlias(asked)
	if _, known := domain.ActiveModelCatalog().Tool(normalized); !known {
		return "", "", domain.InvalidInput(apiv3.CodeInvalidField, "preferred_tool is not a tool Odea knows.",
			"Send a tool name (odea machines) or none.")
	}
	if _, err := s.checkPreferredTool(ctx, ownerUserID, account.ID, normalized); err != nil {
		return "", "", err
	}
	return current, normalized, nil
}

func (s *Service) ApplySubscriptionSetting(ctx context.Context, actor domain.Actor, accountID int64, setting apiv3.SubscriptionSetting, value string) error {
	switch setting {
	case apiv3.SubscriptionSettingMode:
		return s.SetToolAccountMode(ctx, actor, accountID, apiv3.SubscriptionMode(value))
	case apiv3.SubscriptionSettingPreferredTool:
		if value == domain.SettingNoPreferredTool {
			value = ""
		}
		_, err := s.SetToolAccountPreferredTool(ctx, actor, accountID, value)
		return err
	case apiv3.SubscriptionSettingPromptCacheTTL:
		if value == domain.SettingDefaultCacheTTL {
			value = ""
		}
		_, err := s.SetToolAccountPromptCacheTTL(ctx, actor, accountID, value)
		return err
	case apiv3.SubscriptionSettingCreditPerMonth, apiv3.SubscriptionSettingCreditRenewsOn:
		return s.applyKeyCredit(ctx, actor, accountID, setting, value)
	}
	return domain.InvalidInput(apiv3.CodeInvalidField, "setting is not valid.", "Send mode, preferred_tool, prompt_cache_ttl, credit_per_month_usd or credit_renews_on.")
}

func (s *Service) applyKeyCredit(ctx context.Context, actor domain.Actor, accountID int64, setting apiv3.SubscriptionSetting, value string) error {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return err
	}
	accounts, err := s.stores.ToolAccountModes.ListToolAccountsByOwner(ctx, userID)
	if err != nil {
		return err
	}
	found := slices.IndexFunc(accounts, func(account domain.ToolAccount) bool { return account.ID == accountID })
	if found < 0 {
		return domain.NotFound(apiv3.CodeNotFound, "Tool account not found.", "Verify account_id.")
	}
	_, _, terms, ref := domain.ProposedKeyCredit(accounts[found], setting, value)
	if ref != nil {
		return ref
	}
	return s.SetToolAccountKeyTerms(ctx, actor, accountID, terms)
}
