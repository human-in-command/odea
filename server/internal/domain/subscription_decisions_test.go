package domain

import (
	"testing"
	"time"
)

func subTestModel(tool, provider, id string, rank int, accountID int64) AvailableModel {
	return AvailableModel{
		ID:            id,
		Tool:          tool,
		Account:       provider,
		ToolAccountID: accountID,
		Rank:          rank,
	}
}

func subTestQuota(provider string, pct float64, now time.Time) QuotaAccount {
	reset := now.Add(4 * time.Hour)
	return QuotaAccount{
		Provider: provider,
		Quotas:   map[string]float64{"5h": pct},
		Resets:   map[string]*time.Time{"5h": &reset},
		Now:      now,
	}
}

func subTestWindow(accountID int64, pct float64, now time.Time) QuotaWindow {
	reset := now.Add(4 * time.Hour)
	u := pct
	return QuotaWindow{
		ToolAccountID: accountID,
		WindowName:    "5h",
		Utilization:   &u,
		ResetsAt:      &reset,
		MeasuredAt:    now,
	}
}

func buildTestArbiter(accounts []ToolAccount, quotas []QuotaWindow, insts []Installation, launches []ProviderLastLaunch, active map[int64]int, now time.Time) Arbiter {
	arb := NewDefaultArbiter()
	arb.Suspended = SuspendedAccounts(accounts)
	arb.ManualOnly = ManualOnlyAccounts(accounts)
	arb.Unknown = UnknownFillings(accounts, quotas, now)
	arb.AccountTiers = BillingTiersOf(accounts)
	arb.QuotaPaused = QuotaPausedProviders(accounts, now)
	arb.LastLaunch = LastLaunchByProvider(launches)
	arb.LocalUnavailable = LocalUnavailableOf(insts, accounts, active)
	arb.PreferredTools = PreferredToolsOf(accounts)
	return arb
}

func TestSubscriptionDecisions_Suspension(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name      string
		suspended []bool
		wantID    int64
	}{
		{"2 subs: first suspended -> second picked", []bool{true, false}, 20},
		{"2 subs: second suspended -> first picked", []bool{false, true}, 10},
		{"3 subs: first and second suspended -> third picked", []bool{true, true, false}, 30},
		{"3 subs: second and third suspended -> first picked", []bool{false, true, true}, 10},
		{"3 subs: first and third suspended -> second picked", []bool{true, false, true}, 20},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var accounts []ToolAccount
			var models []AvailableModel
			qa := make(map[string]QuotaAccount)
			var windows []QuotaWindow
			var ias []InstallationAccount
			for i, susp := range tc.suspended {
				id := int64((i + 1) * 10)
				accounts = append(accounts, ToolAccount{
					ID: id, Provider: "anthropic", Type: AccountTypeSubscription,
					BillingTier: BillingTierPaid, Suspended: susp,
				})
				models = append(models, subTestModel("opencode", "anthropic", "claude-sonnet-5-5", AdvancedRank, id))
				qa[SubscriptionKey(id, "anthropic")] = subTestQuota("anthropic", 25, now)
				windows = append(windows, subTestWindow(id, 25, now))
				ias = append(ias, InstallationAccount{
					ToolAccountID: id, Provider: "anthropic", Models: []byte(`["claude-sonnet-5-5"]`),
				})
			}
			arb := buildTestArbiter(accounts, windows, nil, nil, nil, now)
			choice := arb.Choose(models, qa, AdvancedRank, nil)
			if choice == nil || choice.Model.ToolAccountID != tc.wantID {
				t.Fatalf("Choose = %+v, want account %d", choice, tc.wantID)
			}
			inst := Installation{ID: 1, Tool: "opencode", Accounts: ias}
			res := ResolveLaunchAccount(LaunchAccountInput{
				Installation: inst, ModelID: "claude-sonnet-5-5",
				Accounts: accounts, Quotas: windows, Now: now,
			})
			if res.Suspended != nil || res.AccountID == nil || *res.AccountID != tc.wantID {
				t.Fatalf("ResolveLaunchAccount = %+v, want account %d", res, tc.wantID)
			}
			filtered := WithoutSuspendedInstallations([]Installation{inst}, accounts)
			if len(filtered) != 1 || len(filtered[0].Accounts) != 1 || filtered[0].Accounts[0].ToolAccountID != tc.wantID {
				t.Fatalf("WithoutSuspendedInstallations = %+v, want only account %d", filtered, tc.wantID)
			}
			if ref := CheckToolNotSuspended("opencode", []Installation{inst}, accounts); ref != nil {
				t.Fatalf("CheckToolNotSuspended refused active sibling: %v", ref)
			}
			for i, susp := range tc.suspended {
				id := int64((i + 1) * 10)
				got := StoredChoiceNeedsArbitration(ChoiceOdea, &id, "anthropic", "", "", accounts, now)
				if got != susp {
					t.Errorf("StoredChoiceNeedsArbitration(account=%d) = %v, want %v", id, got, susp)
				}
			}
			var tried []TriedAttempt
			for i, susp := range tc.suspended {
				if susp {
					tried = append(tried, TriedAttempt{Account: int64((i + 1) * 10)})
				}
			}
			keptInsts := FilterInstallationsForTried([]Installation{inst}, tried)
			keptModels := FilterModelsForTried(models, accounts, keptInsts, tried)
			if len(keptModels) != 1 || keptModels[0].ToolAccountID != tc.wantID {
				t.Fatalf("FilterModelsForTried = %+v, want account %d", keptModels, tc.wantID)
			}
		})
	}

	t.Run("newly added subscription is never born suspended", func(t *testing.T) {
		accounts := []ToolAccount{
			{ID: 10, Provider: "anthropic", Type: AccountTypeSubscription, Suspended: true},
			{ID: 20, Provider: "anthropic", Type: AccountTypeSubscription},
		}
		s := ReadSuspensions(accounts)
		if !s.Account(10) || s.Account(20) {
			t.Fatalf("ReadSuspensions: acc10=%v acc20=%v, want true/false", s.Account(10), s.Account(20))
		}
		if s.AllOfProvider("anthropic") {
			t.Fatal("AllOfProvider must be false when sibling is active")
		}
		if ref, known := CheckAccountNotSuspended(20, "claude-code", accounts); !known || ref != nil {
			t.Fatalf("CheckAccountNotSuspended(20) = (%v, %v), want (nil, true)", ref, known)
		}
		if ref, known := CheckAccountNotSuspended(10, "claude-code", accounts); !known || ref == nil {
			t.Fatalf("CheckAccountNotSuspended(10) = (%v, %v), want refusal", ref, known)
		}
	})
}

func TestSubscriptionDecisions_ManualOnly(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name   string
		manual []bool
		wantID int64
	}{
		{"2 subs: first manual -> second picked", []bool{true, false}, 20},
		{"2 subs: second manual -> first picked", []bool{false, true}, 10},
		{"3 subs: first+second manual -> third picked", []bool{true, true, false}, 30},
		{"3 subs: second+third manual -> first picked", []bool{false, true, true}, 10},
		{"3 subs: first+third manual -> second picked", []bool{true, false, true}, 20},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var accounts []ToolAccount
			var models []AvailableModel
			var windows []QuotaWindow
			qa := make(map[string]QuotaAccount)
			for i, m := range tc.manual {
				id := int64((i + 1) * 10)
				accounts = append(accounts, ToolAccount{
					ID: id, Provider: "google", Type: AccountTypeSubscription,
					BillingTier: BillingTierPaid, ManualOnly: m,
				})
				models = append(models, subTestModel("opencode", "google", "gemini-4-hydrogen-medium", StandardRank, id))
				qa[SubscriptionKey(id, "google")] = subTestQuota("google", 20, now)
				windows = append(windows, subTestWindow(id, 20, now))
			}
			arb := buildTestArbiter(accounts, windows, nil, nil, nil, now)
			choice := arb.Choose(models, qa, StandardRank, nil)
			if choice == nil || choice.Model.ToolAccountID != tc.wantID {
				t.Fatalf("Choose = %+v, want account %d", choice, tc.wantID)
			}
		})
	}
}

func TestSubscriptionDecisions_UnknownFilling(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)

	t.Run("Manual API key is never auto-chosen beside measured sibling plan", func(t *testing.T) {
		for _, tc := range []struct {
			name     string
			accounts []ToolAccount
			wantID   int64
		}{
			{
				name: "2 subs: measured plan first, unmeasured paid API key second",
				accounts: []ToolAccount{
					{ID: 10, Provider: "anthropic", Type: AccountTypeSubscription, BillingTier: BillingTierPaid},
					{ID: 20, Provider: "anthropic", Type: AccountTypeAPI, BillingTier: BillingTierPaid, ManualOnly: true},
				},
				wantID: 10,
			},
			{
				name: "2 subs: unmeasured paid API key first, measured plan second",
				accounts: []ToolAccount{
					{ID: 10, Provider: "anthropic", Type: AccountTypeAPI, BillingTier: BillingTierPaid, ManualOnly: true},
					{ID: 20, Provider: "anthropic", Type: AccountTypeSubscription, BillingTier: BillingTierPaid},
				},
				wantID: 20,
			},
			{
				name: "3 subs: two unmeasured paid API keys + one measured plan",
				accounts: []ToolAccount{
					{ID: 10, Provider: "anthropic", Type: AccountTypeAPI, BillingTier: BillingTierPaid, ManualOnly: true},
					{ID: 20, Provider: "anthropic", Type: AccountTypeAPI, BillingTier: BillingTierPaid, ManualOnly: true},
					{ID: 30, Provider: "anthropic", Type: AccountTypeSubscription, BillingTier: BillingTierPaid},
				},
				wantID: 30,
			},
			{
				name: "3 subs: unmeasured API key + measured plan + unmeasured API key",
				accounts: []ToolAccount{
					{ID: 10, Provider: "anthropic", Type: AccountTypeAPI, BillingTier: BillingTierPaid, ManualOnly: true},
					{ID: 20, Provider: "anthropic", Type: AccountTypeSubscription, BillingTier: BillingTierPaid},
					{ID: 30, Provider: "anthropic", Type: AccountTypeAPI, BillingTier: BillingTierPaid, ManualOnly: true},
				},
				wantID: 20,
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				var models []AvailableModel
				qa := make(map[string]QuotaAccount)
				windows := []QuotaWindow{subTestWindow(tc.wantID, 80, now)}
				for _, acc := range tc.accounts {
					models = append(models, subTestModel("opencode", "anthropic", "claude-sonnet-5-5", AdvancedRank, acc.ID))
					if acc.ID == tc.wantID {
						qa[SubscriptionKey(acc.ID, "anthropic")] = subTestQuota("anthropic", 80, now)
					} else {
						qa[SubscriptionKey(acc.ID, "anthropic")] = QuotaAccount{Provider: "anthropic", Now: now}
					}
				}
				arb := buildTestArbiter(tc.accounts, windows, nil, nil, nil, now)
				choice := arb.Choose(models, qa, AdvancedRank, nil)
				if choice == nil || choice.Model.ToolAccountID != tc.wantID {
					t.Fatalf("Choose = %+v, want measured plan %d", choice, tc.wantID)
				}
				qa[SubscriptionKey(tc.wantID, "anthropic")] = subTestQuota("anthropic", 100, now)
				choiceSat := arb.Choose(models, qa, AdvancedRank, nil)
				if choiceSat == nil || choiceSat.Model.ToolAccountID != tc.wantID {
					t.Fatalf("with measured plan saturated, Choose = %+v, want %d (never a Manual API key)", choiceSat, tc.wantID)
				}
			})
		}
	})

	t.Run("paid unmeasured subscription never auto-chosen beside free auto-pick sibling", func(t *testing.T) {
		for _, reverse := range []bool{false, true} {
			accounts := []ToolAccount{
				{ID: 10, Provider: "mistral", Type: AccountTypeSubscription, BillingTier: BillingTierPaid},
				{ID: 20, Provider: "mistral", Type: AccountTypeSubscription, BillingTier: BillingTierFree, AutoPick: true},
				{ID: 30, Provider: "anthropic", Type: AccountTypeSubscription, Capabilities: []byte(`{"present":{"odea/account.quota.read":{}}}`)},
			}
			wantID := int64(20)
			if reverse {
				accounts[0].ID, accounts[1].ID = 20, 10
				accounts[0], accounts[1] = accounts[1], accounts[0]
				wantID = 10
			}
			unknown := UnknownFillings(accounts, nil, now)
			for _, acc := range accounts[:2] {
				isUnk := unknown[SubscriptionKey(acc.ID, "mistral")]
				if (acc.ID == wantID) == isUnk {
					t.Fatalf("reverse=%v acc %d unknown=%v, want %v", reverse, acc.ID, isUnk, acc.ID != wantID)
				}
			}
		}
	})
}

func TestSubscriptionDecisions_SaturationAndPace(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name   string
		pcts   []float64
		wantID int64
	}{
		{"2 subs: first saturated, second has room", []float64{100, 35}, 20},
		{"2 subs: second saturated, first has room", []float64{35, 100}, 10},
		{"2 subs: higher pace (lower utilization) wins first", []float64{20, 70}, 10},
		{"2 subs: higher pace (lower utilization) wins second", []float64{70, 20}, 20},
		{"3 subs: first+second saturated -> third wins", []float64{100, 100, 40}, 30},
		{"3 subs: middle has most room", []float64{80, 15, 60}, 20},
		{"3 subs: first has most room", []float64{10, 50, 95}, 10},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var accounts []ToolAccount
			var models []AvailableModel
			var windows []QuotaWindow
			qa := make(map[string]QuotaAccount)
			for i, pct := range tc.pcts {
				id := int64((i + 1) * 10)
				accounts = append(accounts, ToolAccount{
					ID: id, Provider: "anthropic", Type: AccountTypeSubscription, BillingTier: BillingTierPaid,
				})
				models = append(models, subTestModel("opencode", "anthropic", "claude-sonnet-5-5", AdvancedRank, id))
				qa[SubscriptionKey(id, "anthropic")] = subTestQuota("anthropic", pct, now)
				windows = append(windows, subTestWindow(id, pct, now))
			}
			arb := buildTestArbiter(accounts, windows, nil, nil, nil, now)
			choice := arb.Choose(models, qa, AdvancedRank, nil)
			if choice == nil || choice.Model.ToolAccountID != tc.wantID {
				t.Fatalf("Choose = %+v, want account %d", choice, tc.wantID)
			}
		})
	}
}

func TestSubscriptionDecisions_BillingTier(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name   string
		tiers  []BillingTier
		wantID int64
	}{
		{"2 subs: free first beats paid second", []BillingTier{BillingTierFree, BillingTierPaid}, 10},
		{"2 subs: free second beats paid first", []BillingTier{BillingTierPaid, BillingTierFree}, 20},
		{"3 subs: paid, paid, free -> third wins", []BillingTier{BillingTierPaid, BillingTierPaid, BillingTierFree}, 30},
		{"3 subs: paid, free, paid -> second wins", []BillingTier{BillingTierPaid, BillingTierFree, BillingTierPaid}, 20},
		{"3 subs: free, paid, paid -> first wins", []BillingTier{BillingTierFree, BillingTierPaid, BillingTierPaid}, 10},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var accounts []ToolAccount
			var models []AvailableModel
			var windows []QuotaWindow
			qa := make(map[string]QuotaAccount)
			for i, tier := range tc.tiers {
				id := int64((i + 1) * 10)
				accounts = append(accounts, ToolAccount{
					ID: id, Provider: "google", Type: AccountTypeSubscription,
					BillingTier: tier, AutoPick: tier == BillingTierFree,
				})
				models = append(models, subTestModel("opencode", "google", "gemini-4-hydrogen-medium", StandardRank, id))
				qa[SubscriptionKey(id, "google")] = subTestQuota("google", 30, now)
				windows = append(windows, subTestWindow(id, 30, now))
			}
			arb := buildTestArbiter(accounts, windows, nil, nil, nil, now)
			choice := arb.Choose(models, qa, StandardRank, nil)
			if choice == nil || choice.Model.ToolAccountID != tc.wantID {
				t.Fatalf("Choose = %+v, want account %d", choice, tc.wantID)
			}
		})
	}
}

func TestSubscriptionDecisions_QuotaPause(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	pausedCaps := WriteAccountBackoff(nil, "", &AccountBackoff{N: 1, Until: now.Add(20 * time.Minute), Reason: "429"})
	cases := []struct {
		name   string
		paused []bool
		wantID int64
	}{
		{"2 subs: first paused -> second picked", []bool{true, false}, 20},
		{"2 subs: second paused -> first picked", []bool{false, true}, 10},
		{"3 subs: first+second paused -> third picked", []bool{true, true, false}, 30},
		{"3 subs: second+third paused -> first picked", []bool{false, true, true}, 10},
		{"3 subs: first+third paused -> second picked", []bool{true, false, true}, 20},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var accounts []ToolAccount
			var models []AvailableModel
			qa := make(map[string]QuotaAccount)
			for i, p := range tc.paused {
				id := int64((i + 1) * 10)
				var caps []byte
				if p {
					caps = pausedCaps
				}
				accounts = append(accounts, ToolAccount{
					ID: id, Provider: "openrouter", Type: AccountTypeSubscription,
					BillingTier: BillingTierFree, AutoPick: true, Capabilities: caps,
				})
				models = append(models, subTestModel("opencode", "openrouter", "openrouter/free-model", StandardRank, id))
				qa[SubscriptionKey(id, "openrouter")] = QuotaAccount{Provider: "openrouter", Now: now}
			}
			arb := buildTestArbiter(accounts, nil, nil, nil, nil, now)
			choice := arb.Choose(models, qa, StandardRank, nil)
			if choice == nil || choice.Model.ToolAccountID != tc.wantID {
				t.Fatalf("Choose = %+v, want account %d", choice, tc.wantID)
			}
			for i, p := range tc.paused {
				id := int64((i + 1) * 10)
				if got := StoredChoiceNeedsArbitration(ChoiceOdea, &id, "openrouter", "", "", accounts, now); got != p {
					t.Errorf("StoredChoiceNeedsArbitration(account=%d) = %v, want %v", id, got, p)
				}
			}
		})
	}
}

func TestSubscriptionDecisions_Rotation(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	t1 := now.Add(-30 * time.Minute)
	t2 := now.Add(-20 * time.Minute)
	t3 := now.Add(-10 * time.Minute)
	cases := []struct {
		name     string
		count    int
		launches []ProviderLastLaunch
		wantID   int64
	}{
		{"2 subs: first launched more recently -> second wins", 2, []ProviderLastLaunch{{Provider: "openrouter", AccountID: 10, At: t2}, {Provider: "openrouter", AccountID: 20, At: t1}}, 20},
		{"2 subs: second launched more recently -> first wins", 2, []ProviderLastLaunch{{Provider: "openrouter", AccountID: 10, At: t1}, {Provider: "openrouter", AccountID: 20, At: t2}}, 10},
		{"2 subs: first launched, second never -> second wins", 2, []ProviderLastLaunch{{Provider: "openrouter", AccountID: 10, At: t1}}, 20},
		{"3 subs: third never launched -> third wins", 3, []ProviderLastLaunch{{Provider: "openrouter", AccountID: 10, At: t1}, {Provider: "openrouter", AccountID: 20, At: t2}}, 30},
		{"3 subs: oldest is second -> second wins", 3, []ProviderLastLaunch{{Provider: "openrouter", AccountID: 10, At: t2}, {Provider: "openrouter", AccountID: 20, At: t1}, {Provider: "openrouter", AccountID: 30, At: t3}}, 20},
		{"3 subs: oldest is first -> first wins", 3, []ProviderLastLaunch{{Provider: "openrouter", AccountID: 10, At: t1}, {Provider: "openrouter", AccountID: 20, At: t3}, {Provider: "openrouter", AccountID: 30, At: t2}}, 10},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var accounts []ToolAccount
			var models []AvailableModel
			qa := make(map[string]QuotaAccount)
			for i := range tc.count {
				id := int64((i + 1) * 10)
				accounts = append(accounts, ToolAccount{
					ID: id, Provider: "openrouter", Type: AccountTypeSubscription,
					BillingTier: BillingTierFree, AutoPick: true,
				})
				models = append(models, subTestModel("opencode", "openrouter", "openrouter/free-model", StandardRank, id))
				qa[SubscriptionKey(id, "openrouter")] = QuotaAccount{Provider: "openrouter", Now: now}
			}
			arb := buildTestArbiter(accounts, nil, nil, tc.launches, nil, now)
			choice := arb.Choose(models, qa, StandardRank, nil)
			if choice == nil || choice.Model.ToolAccountID != tc.wantID {
				t.Fatalf("Choose = %+v, want account %d", choice, tc.wantID)
			}
		})
	}
}
