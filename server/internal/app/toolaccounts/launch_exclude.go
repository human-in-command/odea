package toolaccounts

import (
	"context"
	"fmt"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
)

// boardExcludingTried builds the arbitration board with a retry chain's tried list
// applied (#1007): the installations without the tried account links, then the
// models no remaining account can serve. The board itself keeps every account, so
// billing tiers and quotas stay correct.
func (s *Service) boardExcludingTried(ctx context.Context, ownerUserID int64, installations []domain.Installation, exclude []domain.TriedAttempt) (*arbitrationBoard, error) {
	filtered := domain.FilterInstallationsForTried(installations, exclude)
	board, err := s.loadArbitrationBoardWithAccounts(ctx, ownerUserID, filtered, nil)
	if err != nil {
		return nil, err
	}
	// A model stays only if an installation of this machine is still linked to a
	// remaining account of its provider.
	board.models = domain.FilterModelsForTried(board.models, board.toolAccounts, filtered, exclude)
	// In a chain, a subscription known to be empty counts as refused (#1007): its
	// models leave the board, so arbitration picks another one. The first launch
	// keeps its behaviour (the saturated choice is reported with its reason).
	kept := board.models[:0]
	for _, m := range board.models {
		if board.arb.IsSaturatedModel(m, board.accounts) {
			continue
		}
		kept = append(kept, m)
	}
	board.models = kept
	return board, nil
}

// loadArbitrationBoardWithAccounts is loadArbitrationBoard with a preloaded account
// list (a retry chain passes the accounts left after its tried exclusions, #1007).
func (s *Service) loadArbitrationBoardWithAccounts(ctx context.Context, ownerUserID int64, installations []domain.Installation, preloaded []domain.ToolAccount) (*arbitrationBoard, error) {
	b := &arbitrationBoard{now: s.clock.Now().UTC(), arb: domain.NewDefaultArbiter()}
	var err error
	accounts := preloaded
	if accounts == nil {
		accounts, err = s.stores.ToolAccounts.ListToolAccountsByOwner(ctx, ownerUserID)
		if err != nil {
			return nil, err
		}
	}
	b.toolAccounts = accounts
	quotas, err := s.stores.Quotas.ListQuotasByOwner(ctx, ownerUserID)
	if err != nil {
		return nil, err
	}
	if b.overrides, err = s.stores.LevelOverrides.ListUserLevelOverrides(ctx, ownerUserID); err != nil {
		return nil, fmt.Errorf("list level overrides of owner %d: %w", ownerUserID, err)
	}
	if b.choices, err = s.stores.Levels.ListUserLevelModelChoices(ctx, ownerUserID); err != nil {
		return nil, fmt.Errorf("list level model choices of owner %d: %w", ownerUserID, err)
	}

	quotasByAcc := make(map[int64][]domain.QuotaWindow)
	for _, q := range quotas {
		quotasByAcc[q.ToolAccountID] = append(quotasByAcc[q.ToolAccountID], q)
	}
	b.accounts = make(map[string]domain.QuotaAccount, len(accounts)*2)
	b.quotasByProv = make(map[string][]domain.QuotaWindow)
	b.quotasByKey = make(map[string][]domain.QuotaWindow, len(accounts)*2)
	for _, acc := range accounts {
		key := domain.SubscriptionKey(acc.ID, acc.Provider)
		wins := quotasByAcc[acc.ID]
		b.quotasByKey[key] = wins
		b.accounts[key] = domain.BuildScopedQuotaAccount(acc.Provider, wins, b.now)
		b.quotasByProv[acc.Provider] = append(b.quotasByProv[acc.Provider], wins...)
	}
	for prov, wins := range b.quotasByProv {
		b.accounts[prov] = BuildQuotaAccount(prov, wins, b.now)
	}
	b.arb.ManualOnly = domain.ManualOnlyAccounts(accounts)
	b.arb.Suspended = domain.SuspendedAccounts(accounts)
	b.arb.UnusableKey = domain.UnusableKeyAccounts(accounts)
	b.arb.Unknown = domain.UnknownFillings(domain.AccountsOn(installations, accounts), quotas, b.now)
	b.arb.PreferredTools = domain.PreferredToolsOf(accounts)
	if b.arb.LastLaunch, err = s.lastLaunchByProvider(ctx, ownerUserID); err != nil {
		return nil, err
	}
	b.arb.AccountTiers = domain.BillingTiersOf(accounts)
	b.arb.PaidPerUse = domain.PaidPerUseOf(accounts)
	b.arb.QuotaPaused = domain.QuotaPausedProviders(accounts, b.now)
	var activeByAccount map[int64]int
	hasLocal := false
	for _, acc := range accounts {
		if domain.EffectiveAccountBillingTier(acc) == domain.BillingTierLocal {
			hasLocal = true
			break
		}
	}
	if hasLocal {
		openSessions, err := s.stores.Quotas.ListOpenSessionsForArbitration(ctx, ownerUserID)
		if err != nil {
			return nil, fmt.Errorf("list open sessions of owner %d: %w", ownerUserID, err)
		}
		activeByAccount = domain.CountActiveSessionsByAccount(openSessions)
	}
	b.arb.LocalUnavailable = domain.LocalUnavailableOf(installations, accounts, activeByAccount)
	b.catalog = domain.ExpandCatalogForInstallations(
		domain.ExpandLocalGridModels(domain.ModelsFor(installations), accounts),
		installations,
		accounts,
	)
	b.catalog = domain.WithKeyModels(b.catalog, installations, accounts, b.choices, b.overrides)
	// The known installations go in unfiltered: filtering suspended ones here
	// first would leave an empty list that no longer says whether any
	// installation was known at all (#732).
	b.models = shared.ResolveArbitrableModelsForAccounts(installations, accounts, b.choices, b.overrides)
	return b, nil
}
