package orchestration

import (
	"fmt"
	"testing"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
)

func buildMultiSubBoard(now time.Time, accounts []domain.ToolAccount, quotas []domain.QuotaWindow, insts []domain.Installation) *arbitrationBoard {
	b := &arbitrationBoard{
		now:          now,
		toolAccounts: accounts,
		arb:          domain.NewDefaultArbiter(),
		accounts:     make(map[string]domain.QuotaAccount, len(accounts)*2),
		quotasByProv: make(map[string][]domain.QuotaWindow),
		quotasByKey:  make(map[string][]domain.QuotaWindow, len(accounts)),
	}
	quotasByAcc := make(map[int64][]domain.QuotaWindow)
	for _, q := range quotas {
		quotasByAcc[q.ToolAccountID] = append(quotasByAcc[q.ToolAccountID], q)
	}
	for _, acc := range accounts {
		key := domain.SubscriptionKey(acc.ID, acc.Provider)
		wins := quotasByAcc[acc.ID]
		b.quotasByKey[key] = wins
		b.accounts[key] = domain.BuildScopedQuotaAccount(acc.Provider, wins, now)
		b.quotasByProv[acc.Provider] = append(b.quotasByProv[acc.Provider], wins...)
	}
	for prov, wins := range b.quotasByProv {
		b.accounts[prov] = BuildQuotaAccount(prov, wins, now)
	}
	b.arb.ManualOnly = domain.ManualOnlyAccounts(accounts)
	b.arb.Suspended = domain.SuspendedAccounts(accounts)
	b.arb.Unknown = domain.UnknownFillings(accounts, quotas, now)
	b.arb.PreferredTools = domain.PreferredToolsOf(accounts)
	b.arb.AccountTiers = domain.BillingTiersOf(accounts)
	b.arb.QuotaPaused = domain.QuotaPausedProviders(accounts, now)
	b.catalog = domain.ExpandCatalogForInstallations(
		domain.ExpandLocalGridModels(domain.ModelsFor(insts), accounts),
		insts,
		accounts,
	)
	b.models = shared.ResolveArbitrableModelsForAccounts(insts, accounts, nil, nil)
	return b
}

func multiSubInstallations(ids ...int64) []domain.Installation {
	ias := make([]domain.InstallationAccount, 0, len(ids))
	for _, id := range ids {
		ias = append(ias, domain.InstallationAccount{
			ToolAccountID: id,
			Models:        []byte(`["claude-sonnet-5-5","claude-haiku-5-5"]`),
		})
	}
	return []domain.Installation{{
		Tool:         "claude-code",
		Capabilities: []byte(`{"parallel_accounts":true,"models":["claude-sonnet-5-5","claude-haiku-5-5"]}`),
		Accounts:     ias,
	}}
}

func TestLevelsPanelTwoSubscriptionsBothDirections(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	accA, accB := int64(10), int64(11)

	t.Run("suspend A -> B active and chosen", func(t *testing.T) {
		accs := []domain.ToolAccount{
			{ID: accA, Provider: "anthropic", Label: "Plan A", Suspended: true},
			{ID: accB, Provider: "anthropic", Label: "Plan B", Suspended: false},
		}
		quotas := []domain.QuotaWindow{
			levelsPanelWindow(accA, "", "week", 10, now, 3*24*time.Hour),
			levelsPanelWindow(accB, "", "week", 40, now, 3*24*time.Hour),
		}
		b := buildMultiSubBoard(now, accs, quotas, multiSubInstallations(accA, accB))
		lv := b.panelLevel(domain.StandardRank)
		if lv.Chosen == nil || lv.Chosen.AccountID != accB || lv.Chosen.Provider != "anthropic" {
			t.Fatalf("chosen = %+v, want AccountID=%d", lv.Chosen, accB)
		}
		panelAccs := b.panelAccounts(quotas)
		if len(panelAccs) != 2 {
			t.Fatalf("panelAccounts = %+v, want 2 rows", panelAccs)
		}
		if panelAccs[0].ID != accB || panelAccs[0].State != "active" || panelAccs[0].Order != 1 {
			t.Fatalf("row 0 = %+v, want active accB order 1", panelAccs[0])
		}
		if panelAccs[1].ID != accA || panelAccs[1].State != "suspended" || panelAccs[1].Order != 0 {
			t.Fatalf("row 1 = %+v, want suspended accA order 0", panelAccs[1])
		}
	})

	t.Run("suspend B -> A active and chosen", func(t *testing.T) {
		accs := []domain.ToolAccount{
			{ID: accA, Provider: "anthropic", Label: "Plan A", Suspended: false},
			{ID: accB, Provider: "anthropic", Label: "Plan B", Suspended: true},
		}
		quotas := []domain.QuotaWindow{
			levelsPanelWindow(accA, "", "week", 40, now, 3*24*time.Hour),
			levelsPanelWindow(accB, "", "week", 10, now, 3*24*time.Hour),
		}
		b := buildMultiSubBoard(now, accs, quotas, multiSubInstallations(accA, accB))
		lv := b.panelLevel(domain.StandardRank)
		if lv.Chosen == nil || lv.Chosen.AccountID != accA {
			t.Fatalf("chosen = %+v, want AccountID=%d", lv.Chosen, accA)
		}
		if next, _ := b.automaticPick(domain.StandardRank); next == nil || next.Model.ToolAccountID != accA {
			t.Fatalf("next launch = %+v, want AccountID=%d", next, accA)
		}
	})
}

func TestLevelsPanelThreeSubscriptionsAddWhileSuspended(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	accA, accB, accC := int64(10), int64(11), int64(12)
	accs := []domain.ToolAccount{
		{ID: accA, Provider: "anthropic", Label: "Plan A", Suspended: true},
		{ID: accB, Provider: "anthropic", Label: "Plan B", Suspended: false},
		{ID: accC, Provider: "anthropic", Label: "Plan C", Suspended: false},
	}
	quotas := []domain.QuotaWindow{
		levelsPanelWindow(accA, "", "week", 5, now, 3*24*time.Hour),
		levelsPanelWindow(accB, "", "week", 60, now, 3*24*time.Hour),
		levelsPanelWindow(accC, "", "week", 20, now, 3*24*time.Hour),
	}
	b := buildMultiSubBoard(now, accs, quotas, multiSubInstallations(accA, accB, accC))
	lv := b.panelLevel(domain.StandardRank)
	if lv.Chosen == nil || lv.Chosen.AccountID != accC {
		t.Fatalf("chosen = %+v, want AccountID=%d", lv.Chosen, accC)
	}
	reasonByID := map[int64]string{}
	for _, c := range lv.Candidates {
		if c.Tool == "claude-code" && c.ToolAccountID > 0 {
			reasonByID[c.ToolAccountID] = c.Reason
		}
	}
	if reasonByID[accA] != "suspended" || reasonByID[accB] != "runner_up" || reasonByID[accC] != "best_quota" {
		t.Fatalf("candidate reasons by account = %v, want A=suspended B=runner_up C=best_quota", reasonByID)
	}
}

func TestLevelsPanelBackoffAndModelsIsolatedPerSubscription(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	retryUntil := now.Add(20 * time.Minute).Format(time.RFC3339Nano)
	backoffCaps := []byte(fmt.Sprintf(`{"backoff":{"until":%q,"n":2,"reason":"rate_limited"}}`, retryUntil))
	accA, accB := int64(20), int64(21)

	accs := []domain.ToolAccount{
		{ID: accA, Provider: "anthropic", Label: "Free A", BillingTier: domain.BillingTierFree, AutoPick: true, Capabilities: backoffCaps},
		{ID: accB, Provider: "anthropic", Label: "Paid B", BillingTier: domain.BillingTierPaid},
	}
	quotas := []domain.QuotaWindow{
		levelsPanelWindow(accB, "", "week", 25, now, 3*24*time.Hour),
	}
	insts := []domain.Installation{{
		Tool:         "claude-code",
		Capabilities: []byte(`{"parallel_accounts":true,"models":["claude-haiku-5-5","claude-sonnet-5-5"]}`),
		Accounts: []domain.InstallationAccount{
			{ToolAccountID: accA, Models: []byte(`["claude-haiku-5-5"]`)},
			{ToolAccountID: accB, Models: []byte(`["claude-sonnet-5-5"]`)},
		},
	}}

	b := buildMultiSubBoard(now, accs, quotas, insts)
	// Backoff on A must NOT bleed onto B in panelAccounts or panelLevel.
	panelAccs := b.panelAccounts(quotas)
	byID := map[int64]LevelsPanelAccount{}
	for _, a := range panelAccs {
		byID[a.ID] = a
	}
	if byID[accA].RetryAt == nil || byID[accA].BillingTier != domain.BillingTierFree {
		t.Fatalf("accA = %+v, want RetryAt set and BillingTier=free", byID[accA])
	}
	if byID[accB].RetryAt != nil || byID[accB].BillingTier != domain.BillingTierPaid {
		t.Fatalf("accB = %+v, want RetryAt nil and BillingTier=paid", byID[accB])
	}

	// panelLevel candidates: accA carries RetryAt & quota_paused; accB carries no RetryAt & best_quota.
	std := b.panelLevel(domain.StandardRank)
	if std.Chosen == nil || std.Chosen.AccountID != accB {
		t.Fatalf("standard chosen = %+v, want accB", std.Chosen)
	}
	for _, c := range std.Candidates {
		if c.ToolAccountID == accB && c.RetryAt != nil {
			t.Fatalf("backoff leaked onto sibling accB candidate: %+v", c)
		}
		if c.ToolAccountID == accA && c.RetryAt == nil {
			t.Fatalf("expected RetryAt on paused accA candidate: %+v", c)
		}
	}

	// panelModels groups by subscription so both accA's haiku and accB's sonnet are marked Current.
	models := b.panelModels(insts)
	curByModel := map[string]bool{}
	for _, m := range models {
		curByModel[m.Model] = m.Current
	}
	if !curByModel["claude-haiku-5-5"] || !curByModel["claude-sonnet-5-5"] {
		t.Fatalf("panelModels current flags = %v, want both haiku and sonnet current", curByModel)
	}
}
