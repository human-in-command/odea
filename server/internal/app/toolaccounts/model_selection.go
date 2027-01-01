package toolaccounts

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	toolaccountsports "odea/server/internal/ports/toolaccounts"
	"odea/shared/apiv3"
)

func requireUIModelSelectionOperator(actor domain.Actor) error {
	if actor.Kind != domain.ActorOperator && !actor.CanAdmin() {
		return domain.Forbidden(
			apiv3.CodeUIOnly,
			"Model selection overview is reserved for human operators.",
			"Authenticate through the web interface.",
		)
	}
	return nil
}

type uiToolAccountsState struct {
	accViews      []ToolAccountView
	accounts      []domain.ToolAccount
	installations []domain.Installation
	quotaAccounts map[string]domain.QuotaAccount
	arb           domain.Arbiter
}

func (s *Service) loadUIToolAccountsState(ctx context.Context, ownerUserID int64, now time.Time) (uiToolAccountsState, error) {
	data, err := s.stores.ToolAccounts.LoadOwnerToolAccountData(ctx, ownerUserID)
	if err != nil {
		return uiToolAccountsState{}, err
	}
	return s.buildUIToolAccountsState(ctx, ownerUserID, data, now), nil
}

func (s *Service) buildUIToolAccountsState(ctx context.Context, ownerUserID int64, data toolaccountsports.OwnerToolAccountData, now time.Time) uiToolAccountsState {
	activeBySub, idleBySub := s.modelSelectionSessionCounts(ctx, ownerUserID, data.Installations, data.Accounts, now)
	accViews, quotaAccounts, arb := buildModelSelectionAccountViews(data.Accounts, data.Quotas, data.Installations, activeBySub, idleBySub, now)
	choosing := s.stores.KeyCredit.With(ctx, ownerUserID, data.Accounts, data.Quotas, now)
	for _, window := range choosing[len(data.Quotas):] {
		for _, acc := range data.Accounts {
			if acc.ID == window.ToolAccountID {
				held := slices.DeleteFunc(slices.Clone(choosing), func(other domain.QuotaWindow) bool { return other.ToolAccountID != acc.ID })
				quotaAccounts[domain.SubscriptionKey(acc.ID, acc.Provider)] = domain.BuildScopedQuotaAccount(acc.Provider, held, now)
			}
		}
	}
	arb.ReadKeyFacts(data.Accounts, choosing)
	return uiToolAccountsState{
		accViews:      accViews,
		accounts:      data.Accounts,
		installations: data.Installations,
		quotaAccounts: quotaAccounts,
		arb:           arb,
	}
}

func (s *Service) GetUIModelSelection(ctx context.Context, actor domain.Actor) (ModelSelectionView, error) {
	if err := requireUIModelSelectionOperator(actor); err != nil {
		return ModelSelectionView{}, err
	}
	now := s.clock.Now().UTC()
	data, err := s.stores.ToolAccounts.LoadOwnerModelSelectionData(ctx, actor.UserID)
	if err != nil {
		return ModelSelectionView{}, err
	}
	st := s.buildUIToolAccountsState(ctx, actor.UserID, data.OwnerToolAccountData, now)
	autoSwitch := data.AutoSwitchOnUnavailable
	st.arb.LastLaunch = domain.LastLaunchByProvider(data.LastLaunches)
	legacy, choices := data.LevelOverrides, data.LevelChoices
	catalog := domain.ExpandCatalogForInstallations(
		domain.ExpandLocalGridModels(domain.ModelsFor(st.installations), st.accounts),
		st.installations,
		st.accounts,
	)
	catalog = domain.WithKeyModels(catalog, st.installations, st.accounts, choices, legacy)
	inCatalog := declaredModelCatalogFunc(st.installations)
	levels := buildModelSelectionLevels(st.arb, catalog, choices, legacy, st.quotaAccounts, st.accounts, inCatalog)
	return ModelSelectionView{
		AutoSwitchOnUnavailable: autoSwitch,
		Accounts:                st.accViews,
		Levels:                  levels,
		Choices:                 choices,
		EvaluatedAt:             now,
	}, nil
}

func (s *Service) OpenSessionsByAccount(ctx context.Context, ownerUserID int64) (map[int64]int, error) {
	sessions, err := s.stores.Quotas.ListOpenSessionsForArbitration(ctx, ownerUserID)
	if err != nil {
		return nil, err
	}
	return domain.CountActiveSessionsByAccount(sessions), nil
}

func (s *Service) modelSelectionSessionCounts(ctx context.Context, ownerUserID int64, installations []domain.Installation, accounts []domain.ToolAccount, now time.Time) (map[string]int, map[string]int) {
	activeBySub := make(map[string]int)
	idleBySub := make(map[string]int)
	openSessions, sessErr := s.stores.Quotas.ListOpenSessionsForArbitration(ctx, ownerUserID)
	if sessErr != nil || len(openSessions) == 0 {
		return activeBySub, idleBySub
	}
	ids := make([]int64, 0, len(openSessions))
	for _, os := range openSessions {
		ids = append(ids, os.SessionID)
	}
	presences := shared.SessionPresences(ctx, s.ephemeral, ids)
	for _, os := range openSessions {
		subKey := domain.SessionSubscriptionKey(os, installations, accounts)
		if subKey == "" {
			continue
		}
		p := presences[os.SessionID]
		inTurn := p.InTurn != nil && *p.InTurn
		startedAt := os.StartedAt
		cls := domain.ClassifyInFlightSession(inTurn, p.ActivityState, &startedAt, os.LastOwnMessageAt, now)
		switch cls {
		case "active":
			activeBySub[subKey]++
		case "idle":
			idleBySub[subKey]++
		}
	}
	return activeBySub, idleBySub
}

func buildModelSelectionAccountViews(accounts []domain.ToolAccount, quotas []domain.QuotaWindow, installations []domain.Installation, activeBySub, idleBySub map[string]int, now time.Time) ([]ToolAccountView, map[string]domain.QuotaAccount, domain.Arbiter) {
	quotasByAcc := make(map[int64][]domain.QuotaWindow)
	for _, q := range quotas {
		quotasByAcc[q.ToolAccountID] = append(quotasByAcc[q.ToolAccountID], q)
	}
	instByAcc := make(map[int64][]domain.Installation)
	for _, inst := range installations {
		if inst.ToolAccountID != nil {
			instByAcc[*inst.ToolAccountID] = append(instByAcc[*inst.ToolAccountID], inst)
		}
	}
	quotaAccounts := make(map[string]domain.QuotaAccount, len(accounts)*2)
	quotasByProv := make(map[string][]domain.QuotaWindow)
	arb := domain.NewDefaultArbiter()
	accViews := make([]ToolAccountView, 0, len(accounts))
	for _, acc := range accounts {
		subKey := domain.SubscriptionKey(acc.ID, acc.Provider)
		quotasByProv[acc.Provider] = append(quotasByProv[acc.Provider], quotasByAcc[acc.ID]...)
		qa := domain.BuildScopedQuotaAccount(acc.Provider, quotasByAcc[acc.ID], now)
		quotaAccounts[subKey] = qa
		scopesView := make(map[string]ScopeFillingView, len(qa.Scopes))
		for sc, sub := range qa.Scopes {
			scopesView[sc] = ScopeFillingView{Filling: shownFilling(sub.Filling()), Saturated: sub.IsSaturated()}
		}
		active := activeBySub[subKey]
		idle := idleBySub[subKey]
		thresh5h := domain.PreventiveThreshold5h(acc.Provider, active, idle, domain.PreventiveThreshold5hBase, domain.PreventiveThreshold5hFloor)
		state, _ := domain.EvaluateAccountState(quotasByAcc[acc.ID], now, domain.PreventiveThreshold, thresh5h, domain.WallThreshold, nil)
		accViews = append(accViews, ToolAccountView{
			Account:        acc,
			Quotas:         domain.QuotaWindowsAsDeclared(quotasByAcc[acc.ID], acc.Type, acc.Provider),
			Installations:  instByAcc[acc.ID],
			Filling:        shownFilling(qa.Filling()),
			Saturated:      qa.IsSaturated(),
			ActiveSessions: active,
			IdleSessions:   idle,
			Scopes:         scopesView,
			State:          state,
		})
	}
	arb.ManualOnly = domain.ManualOnlyAccounts(accounts)
	arb.Suspended = domain.SuspendedAccounts(accounts)
	arb.UnusableKey = domain.UnusableKeyAccounts(accounts)
	arb.Unknown = domain.UnknownFillings(domain.AccountsOn(installations, accounts), quotas, now)
	arb.PreferredTools = domain.PreferredToolsOf(accounts)
	arb.AccountTiers = domain.BillingTiersOf(accounts)
	arb.ReadKeyFacts(accounts, quotas)
	arb.QuotaPaused = domain.QuotaPausedProviders(accounts, now)
	for prov, wins := range quotasByProv {
		quotaAccounts[prov] = BuildQuotaAccount(prov, wins, now)
	}
	return accViews, quotaAccounts, arb
}

// declaredModelCatalogFunc builds the declared catalog lookup from owner
// installations for out_of_catalog reason reporting, nil when none declares models.
func declaredModelCatalogFunc(installations []domain.Installation) func(tool, modelID string) bool {
	declaredByTool := declaredModelsByTool(installations)
	if len(declaredByTool) == 0 {
		return nil
	}
	return func(tool, modelID string) bool {
		tl := strings.ToLower(domain.NormalizeToolAlias(tool))
		declared := declaredByTool[tl]
		if len(declared) == 0 {
			return false
		}
		_, ok := declared.Match(modelID, "", nil)
		return ok
	}
}

func declaredModelsByTool(installations []domain.Installation) map[string]domain.DeclaredNames {
	declaredByTool := make(map[string]domain.DeclaredNames)
	for _, inst := range installations {
		tl := strings.ToLower(strings.TrimSpace(inst.Tool))
		if tl == "" {
			continue
		}
		ids := domain.ExtractDeclaredModelIDs(inst.Capabilities)
		for _, link := range inst.Accounts {
			ids = append(ids, domain.ExtractDeclaredModelIDsFromArray(link.Models)...)
		}
		if len(ids) == 0 {
			continue
		}
		for _, key := range []string{tl, strings.ToLower(domain.NormalizeToolAlias(inst.Tool))} {
			if key == "" {
				continue
			}
			if declaredByTool[key] == nil {
				declaredByTool[key] = make(domain.DeclaredNames, len(ids))
			}
			for _, id := range ids {
				declaredByTool[key].Add(id)
			}
		}
	}
	return declaredByTool
}

func buildModelSelectionLevels(arb domain.Arbiter, catalog []domain.AvailableModel, choices []domain.LevelModelChoice, legacy []domain.UserLevelOverride, quotaAccounts map[string]domain.QuotaAccount, accounts []domain.ToolAccount, inCatalog func(tool, modelID string) bool) []ModelSelectionLevelView {
	effectiveCatalog := domain.ApplyLevelChoices(catalog, choices, legacy)
	ranks := domain.AllLevelRanks
	levels := make([]ModelSelectionLevelView, 0, len(ranks))
	// As a launch tied to no project would get, unless that gives nothing.
	anyProject, noProject := arb, arb.ForProject(domain.ProjectMarks{NoProject: true}, accounts)
	for _, r := range ranks {
		arb := noProject
		choice := arb.Choose(effectiveCatalog, quotaAccounts, r, nil)
		if choice == nil {
			arb = anyProject
			choice = arb.Choose(effectiveCatalog, quotaAccounts, r, nil)
		}
		fb := arb.Fallback(effectiveCatalog, quotaAccounts, r, nil)
		saturated := choice != nil && arb.IsSaturatedModel(choice.Model, quotaAccounts)
		explanation := ""
		if choice != nil {
			explanation = fmt.Sprintf("%s on %s", choice.Model.LevelID(), choice.Model.Account)
			if choice.Filling != nil {
				explanation += fmt.Sprintf(" (%.0f%% full)", *choice.Filling)
			}
			if saturated {
				explanation += " — saturated"
			}
		}
		slug := domain.LevelRoles[r]
		candidates := arb.EvaluateLevelCandidates(catalog, choices, legacy, quotaAccounts, r, choice, inCatalog)
		levels = append(levels, ModelSelectionLevelView{
			Rank:        r,
			Slug:        slug,
			Role:        slug,
			Choice:      choice,
			Fallback:    fb,
			Saturated:   saturated,
			Explanation: explanation,
			Candidates:  candidates,
		})
	}
	return levels
}

func (s *Service) ListUserLevelOverridesByOwners(ctx context.Context, ownerUserIDs []int64) (map[int64][]domain.UserLevelOverride, error) {
	if s == nil || s.stores.LevelOverrides == nil || len(ownerUserIDs) == 0 {
		return nil, nil
	}
	return s.stores.LevelOverrides.ListUserLevelOverridesByOwners(ctx, ownerUserIDs)
}

// Per-level model choices (#838) of all the owners, in one batch query.
func (s *Service) ListUserLevelModelChoicesByOwners(ctx context.Context, ownerUserIDs []int64) (map[int64][]domain.LevelModelChoice, error) {
	if s == nil || s.stores.Levels == nil || len(ownerUserIDs) == 0 {
		return nil, nil
	}
	return s.stores.Levels.ListUserLevelModelChoicesByOwners(ctx, ownerUserIDs)
}

func (s *Service) ListUIToolAccounts(ctx context.Context, actor domain.Actor) ([]ToolAccountView, error) {
	if err := requireUIModelSelectionOperator(actor); err != nil {
		return nil, err
	}
	st, err := s.loadUIToolAccountsState(ctx, actor.UserID, s.clock.Now().UTC())
	if err != nil {
		return nil, err
	}
	return st.accViews, nil
}
