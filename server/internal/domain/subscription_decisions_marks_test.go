package domain

import (
	"testing"
	"time"
)

func TestSubscriptionDecisions_ZDR(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	zdrProject := ProjectMarks{Name: "acme-client", ClientZDR: true}
	cases := []struct {
		name   string
		marks  []ZDRMark
		tiers  []BillingTier
		wantID int64
	}{
		{"2 subs: first ZDR, second unmarked -> first wins", []ZDRMark{ZDRMarkYes, ""}, []BillingTier{BillingTierPaid, BillingTierPaid}, 10},
		{"2 subs: second ZDR, first unmarked -> second wins", []ZDRMark{"", ZDRMarkYes}, []BillingTier{BillingTierPaid, BillingTierPaid}, 20},
		{"3 subs: only third ZDR -> third wins", []ZDRMark{"", ZDRMarkNo, ZDRMarkYes}, []BillingTier{BillingTierPaid, BillingTierPaid, BillingTierPaid}, 30},
		{"3 subs: free ZDR excluded, paid ZDR second wins", []ZDRMark{ZDRMarkYes, ZDRMarkYes, ""}, []BillingTier{BillingTierFree, BillingTierPaid, BillingTierPaid}, 20},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var accounts []ToolAccount
			var models []AvailableModel
			var windows []QuotaWindow
			var ias []InstallationAccount
			qa := make(map[string]QuotaAccount)
			for i, mark := range tc.marks {
				id := int64((i + 1) * 10)
				accounts = append(accounts, ToolAccount{
					ID: id, Provider: "anthropic", Type: AccountTypeSubscription,
					BillingTier: tc.tiers[i], ZDR: mark, AutoPick: tc.tiers[i] == BillingTierFree,
				})
				models = append(models, subTestModel("opencode", "anthropic", "claude-sonnet-5-5", AdvancedRank, id))
				qa[SubscriptionKey(id, "anthropic")] = subTestQuota("anthropic", 30, now)
				windows = append(windows, subTestWindow(id, 30, now))
				ias = append(ias, InstallationAccount{
					ToolAccountID: id, Provider: "anthropic", Models: []byte(`["claude-sonnet-5-5"]`),
				})
			}
			inst := Installation{ID: 1, Tool: "opencode", Accounts: ias}
			arb := buildTestArbiter(accounts, windows, nil, nil, nil, now).ForProject(zdrProject, accounts)
			choice := arb.Choose(models, qa, AdvancedRank, nil)
			if choice == nil || choice.Model.ToolAccountID != tc.wantID {
				t.Fatalf("Choose(ZDR) = %+v, want account %d", choice, tc.wantID)
			}
			filteredInsts := InstallationsForProject([]Installation{inst}, accounts, zdrProject)
			if len(filteredInsts) != 1 || len(filteredInsts[0].Accounts) != 1 || filteredInsts[0].Accounts[0].ToolAccountID != tc.wantID {
				t.Fatalf("InstallationsForProject = %+v, want only account %d", filteredInsts, tc.wantID)
			}
			offered := ModelsOffered(models, filteredInsts, accounts, zdrProject, true)
			if len(offered) != 1 || offered[0].ToolAccountID != tc.wantID {
				t.Fatalf("ModelsOffered = %+v, want only account %d", offered, tc.wantID)
			}
			if ref := CheckProjectTool(zdrProject, "opencode", []Installation{inst}, accounts); ref != nil {
				t.Fatalf("CheckProjectTool refused tool with ZDR sibling: %v", ref)
			}
			if ref := CheckProjectModel(zdrProject, "opencode", "claude-sonnet-5-5", []Installation{inst}, accounts); ref != nil {
				t.Fatalf("CheckProjectModel refused model with ZDR sibling: %v", ref)
			}
		})
	}
}

func TestSubscriptionDecisions_Supervised(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	noSup := ProjectMarks{Name: "personal", NoSupervised: true}
	noProj := ProjectMarks{NoProject: true}
	cases := []struct {
		name   string
		sup    []bool
		wantID int64
	}{
		{"2 subs: first supervised -> second picked", []bool{true, false}, 20},
		{"2 subs: second supervised -> first picked", []bool{false, true}, 10},
		{"3 subs: first+second supervised -> third picked", []bool{true, true, false}, 30},
		{"3 subs: first+third supervised -> second picked", []bool{true, false, true}, 20},
		{"3 subs: second+third supervised -> first picked", []bool{false, true, true}, 10},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var accounts []ToolAccount
			var models []AvailableModel
			var windows []QuotaWindow
			var ias []InstallationAccount
			qa := make(map[string]QuotaAccount)
			for i, s := range tc.sup {
				id := int64((i + 1) * 10)
				accounts = append(accounts, ToolAccount{
					ID: id, Provider: "anthropic", Type: AccountTypeSubscription,
					BillingTier: BillingTierPaid, Supervised: s,
				})
				models = append(models, subTestModel("opencode", "anthropic", "claude-sonnet-5-5", AdvancedRank, id))
				qa[SubscriptionKey(id, "anthropic")] = subTestQuota("anthropic", 30, now)
				windows = append(windows, subTestWindow(id, 30, now))
				ias = append(ias, InstallationAccount{
					ToolAccountID: id, Provider: "anthropic", Models: []byte(`["claude-sonnet-5-5"]`),
				})
			}
			inst := Installation{ID: 1, Tool: "opencode", Accounts: ias}
			for _, proj := range []ProjectMarks{noSup, noProj} {
				arb := buildTestArbiter(accounts, windows, nil, nil, nil, now).ForProject(proj, accounts)
				choice := arb.Choose(models, qa, AdvancedRank, nil)
				if choice == nil || choice.Model.ToolAccountID != tc.wantID {
					t.Fatalf("Choose(%+v) = %+v, want account %d", proj, choice, tc.wantID)
				}
			}
			filteredInsts := InstallationsForProject([]Installation{inst}, accounts, noSup)
			if len(filteredInsts) != 1 || len(filteredInsts[0].Accounts) != 1 || filteredInsts[0].Accounts[0].ToolAccountID != tc.wantID {
				t.Fatalf("InstallationsForProject = %+v, want only account %d", filteredInsts, tc.wantID)
			}
			offered := ModelsOffered(models, filteredInsts, accounts, noSup, false)
			if len(offered) != 1 || offered[0].ToolAccountID != tc.wantID {
				t.Fatalf("ModelsOffered = %+v, want only account %d", offered, tc.wantID)
			}
			if ref := CheckProjectTool(noSup, "opencode", []Installation{inst}, accounts); ref != nil {
				t.Fatalf("CheckProjectTool refused tool with unsupervised sibling: %v", ref)
			}
			if ref := CheckProjectModel(noSup, "opencode", "claude-sonnet-5-5", []Installation{inst}, accounts); ref != nil {
				t.Fatalf("CheckProjectModel refused model with unsupervised sibling: %v", ref)
			}
		})
	}
}

func TestSubscriptionDecisions_LocalUnavailable(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	yes, no := true, false
	one, zero := 1, 0
	cases := []struct {
		name   string
		ias    []InstallationAccount
		active map[int64]int
		wantID int64
	}{
		{
			name: "2 local endpoints: first offline -> second picked",
			ias: []InstallationAccount{
				{ToolAccountID: 10, Provider: "local", Available: &no, Status: "offline"},
				{ToolAccountID: 20, Provider: "local", Available: &yes, Status: "ready", AvailableSlots: &one, MaxSlots: &one},
			},
			wantID: 20,
		},
		{
			name: "2 local endpoints: second full by active sessions -> first picked",
			ias: []InstallationAccount{
				{ToolAccountID: 10, Provider: "local", Available: &yes, Status: "ready", AvailableSlots: &one, MaxSlots: &one},
				{ToolAccountID: 20, Provider: "local", Available: &yes, Status: "ready", AvailableSlots: &one, MaxSlots: &one},
			},
			active: map[int64]int{20: 1},
			wantID: 10,
		},
		{
			name: "3 local endpoints: first busy, second zero slots -> third picked",
			ias: []InstallationAccount{
				{ToolAccountID: 10, Provider: "local", Available: &yes, Status: "busy", AvailableSlots: &one, MaxSlots: &one},
				{ToolAccountID: 20, Provider: "local", Available: &yes, Status: "ready", AvailableSlots: &zero, MaxSlots: &one},
				{ToolAccountID: 30, Provider: "local", Available: &yes, Status: "ready", AvailableSlots: &one, MaxSlots: &one},
			},
			wantID: 30,
		},
		{
			name: "3 local endpoints: first unknown availability, third offline -> second picked",
			ias: []InstallationAccount{
				{ToolAccountID: 10, Provider: "local", Available: nil},
				{ToolAccountID: 20, Provider: "local", Available: &yes, Status: "ready", AvailableSlots: &one, MaxSlots: &one},
				{ToolAccountID: 30, Provider: "local", Available: &no, Status: "offline"},
			},
			wantID: 20,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var accounts []ToolAccount
			var models []AvailableModel
			qa := make(map[string]QuotaAccount)
			for _, ia := range tc.ias {
				accounts = append(accounts, ToolAccount{
					ID: ia.ToolAccountID, Provider: "local", Type: AccountTypeLocal, BillingTier: BillingTierLocal,
				})
				models = append(models, subTestModel("opencode", "local", "ep/qwen4-35b-a3b", StandardRank, ia.ToolAccountID))
				qa[SubscriptionKey(ia.ToolAccountID, "local")] = QuotaAccount{Provider: "local", Now: now}
			}
			insts := []Installation{{ID: 1, Tool: "opencode", Accounts: tc.ias}}
			arb := buildTestArbiter(accounts, nil, insts, nil, tc.active, now)
			choice := arb.Choose(models, qa, StandardRank, nil)
			if choice == nil || choice.Model.ToolAccountID != tc.wantID {
				t.Fatalf("Choose(local) = %+v, want local account %d", choice, tc.wantID)
			}
		})
	}
}

func TestSubscriptionDecisions_PreferredTool(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name     string
		prefs    []string
		pcts     []float64
		wantID   int64
		wantTool string
	}{
		{"2 subs: sub 10 wins and uses its preferred tool pi", []string{"pi", "dsh"}, []float64{10, 60}, 10, "pi"},
		{"2 subs: sub 20 wins and uses its preferred tool dsh", []string{"pi", "dsh"}, []float64{60, 10}, 20, "dsh"},
		{"3 subs: sub 30 wins and uses its preferred tool opencode", []string{"pi", "dsh", "opencode"}, []float64{70, 50, 10}, 30, "opencode"},
		{"3 subs: sub 20 wins with no preference and does not inherit sibling preference", []string{"dsh", "", "pi"}, []float64{70, 10, 50}, 20, "claude-code"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var accounts []ToolAccount
			var models []AvailableModel
			var windows []QuotaWindow
			qa := make(map[string]QuotaAccount)
			tools := []string{"opencode", "pi", "dsh", "claude-code"}
			for i, pref := range tc.prefs {
				id := int64((i + 1) * 10)
				accounts = append(accounts, ToolAccount{
					ID: id, Provider: "anthropic", Type: AccountTypeSubscription,
					BillingTier: BillingTierPaid, PreferredTool: pref,
				})
				qa[SubscriptionKey(id, "anthropic")] = subTestQuota("anthropic", tc.pcts[i], now)
				windows = append(windows, subTestWindow(id, tc.pcts[i], now))
				for _, tool := range tools {
					models = append(models, subTestModel(tool, "anthropic", "claude-sonnet-5-5", AdvancedRank, id))
				}
			}
			arb := buildTestArbiter(accounts, windows, nil, nil, nil, now)
			choice := arb.Choose(models, qa, AdvancedRank, nil)
			if choice == nil || choice.Model.ToolAccountID != tc.wantID || choice.Model.Tool != tc.wantTool {
				t.Fatalf("Choose = %+v, want account %d with tool %q", choice, tc.wantID, tc.wantTool)
			}
		})
	}
}

func TestSubscriptionDecisions_ResolveLaunchAccountPreservesPreferredAccountID(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	accounts := []ToolAccount{
		{ID: 10, Provider: "google", Type: AccountTypeSubscription, BillingTier: BillingTierPaid},
		{ID: 20, Provider: "google", Type: AccountTypeSubscription, BillingTier: BillingTierFree, AutoPick: true},
	}
	inst := Installation{
		ID: 1, Tool: "opencode",
		Accounts: []InstallationAccount{
			{ToolAccountID: 10, Provider: "google", Models: []byte(`["gemini-4-hydrogen-medium"]`)},
			{ToolAccountID: 20, Provider: "google", Models: []byte(`["gemini-4-hydrogen-medium"]`)},
		},
	}
	windows := []QuotaWindow{subTestWindow(10, 5, now), subTestWindow(20, 40, now)}
	pref := int64(20)
	res := ResolveLaunchAccount(LaunchAccountInput{
		Installation:       inst,
		ModelID:            "gemini-4-hydrogen-medium",
		PreferredProvider:  "google",
		PreferredAccountID: &pref,
		Accounts:           accounts,
		Quotas:             windows,
		Now:                now,
	})
	if res.AccountID == nil || *res.AccountID != 20 {
		t.Fatalf("ResolveLaunchAccount = %+v, want preferred account 20", res)
	}
}

func TestSubscriptionDecisions_CreditFailoverAndCooldown(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	accounts := []ToolAccount{
		{ID: 10, Provider: "anthropic", Type: AccountTypeSubscription, BillingTier: BillingTierPaid, Suspended: true},
		{ID: 20, Provider: "anthropic", Type: AccountTypeSubscription, BillingTier: BillingTierPaid},
		{ID: 30, Provider: "anthropic", Type: AccountTypeSubscription, BillingTier: BillingTierPaid},
	}
	inst := Installation{
		ID: 1, Tool: "opencode",
		Capabilities: []byte(`{"parallel_accounts":true}`),
		Accounts: []InstallationAccount{
			{ToolAccountID: 10, Provider: "anthropic", Models: []byte(`["claude-sonnet-5-5"]`)},
			{ToolAccountID: 20, Provider: "anthropic", Models: []byte(`["claude-sonnet-5-5"]`)},
			{ToolAccountID: 30, Provider: "anthropic", Models: []byte(`["claude-sonnet-5-5"]`)},
		},
	}
	source := SessionCreditAccount{Basis: CreditBasisAccount, AccountID: 10, Provider: "anthropic"}
	targets := NewCreditTargets(accounts, []Installation{inst}, source, nil, UnavailableCauseSuspended, nil, CreditBoard{}, now)
	if !targets.Serves(targets.Installations[0], subTestModel("opencode", "anthropic", "claude-sonnet-5-5", AdvancedRank, 20)) {
		t.Fatal("targets must serve active sibling 20")
	}
	if !targets.Serves(targets.Installations[0], subTestModel("opencode", "anthropic", "claude-sonnet-5-5", AdvancedRank, 30)) {
		t.Fatal("targets must serve active sibling 30")
	}
	if targets.Serves(targets.Installations[0], subTestModel("opencode", "anthropic", "claude-sonnet-5-5", AdvancedRank, 10)) {
		t.Fatal("targets must reject suspended source 10")
	}

	windows := []QuotaWindow{
		subTestWindow(20, 20, now.Add(-2*time.Minute)),
		subTestWindow(30, 50, now.Add(-2*time.Minute)),
	}
	bySub := QuotasBySubscription(targets.Accounts, windows)
	qa := map[string]QuotaAccount{
		SubscriptionKey(20, "anthropic"): subTestQuota("anthropic", 20, now),
		SubscriptionKey(30, "anthropic"): subTestQuota("anthropic", 50, now),
	}
	recent := LatestCreditSwitchByProvider([]RecentCreditSwitch{
		{TargetProvider: "anthropic", TargetAccountID: 20, SwitchedAt: now.Add(-time.Minute)},
	}, now)
	arb := buildTestArbiter(targets.Accounts, windows, nil, nil, nil, now)
	cands := []AvailableModel{
		subTestModel("opencode", "anthropic", "claude-sonnet-5-5", AdvancedRank, 20),
		subTestModel("opencode", "anthropic", "claude-sonnet-5-5", AdvancedRank, 30),
	}
	choice := arb.ChooseCreditSwitchTarget(cands, qa, bySub, recent, AdvancedRank, UnavailableCauseSuspended, now)
	if choice == nil || choice.Model.ToolAccountID != 30 {
		t.Fatalf("ChooseCreditSwitchTarget = %+v, want account 30 (20 is in cooldown)", choice)
	}
}

func TestSubscriptionDecisions_SingleSubscriptionPerProviderUnchanged(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	accounts := []ToolAccount{
		{ID: 1, Provider: "anthropic", Type: AccountTypeSubscription, BillingTier: BillingTierPaid, ZDR: ZDRMarkYes},
		{ID: 2, Provider: "google", Type: AccountTypeSubscription, BillingTier: BillingTierFree, AutoPick: true},
		{ID: 3, Provider: "openai", Type: AccountTypeSubscription, BillingTier: BillingTierPaid, ManualOnly: true},
	}
	windows := []QuotaWindow{subTestWindow(1, 30, now), subTestWindow(2, 40, now)}
	qa := map[string]QuotaAccount{
		SubscriptionKey(1, "anthropic"): subTestQuota("anthropic", 30, now),
		SubscriptionKey(2, "google"):    subTestQuota("google", 40, now),
		SubscriptionKey(3, "openai"):    subTestQuota("openai", 10, now),
		"anthropic":                     subTestQuota("anthropic", 30, now),
		"google":                        subTestQuota("google", 40, now),
		"openai":                        subTestQuota("openai", 10, now),
	}
	subModels := []AvailableModel{
		subTestModel("claude-code", "anthropic", "claude-sonnet-5-5", AdvancedRank, 1),
		subTestModel("gemini", "google", "gemini-4-hydrogen-high", AdvancedRank, 2),
		subTestModel("codex", "openai", "gpt-6.1-terra", AdvancedRank, 3),
	}
	provModels := []AvailableModel{
		subTestModel("claude-code", "anthropic", "claude-sonnet-5-5", AdvancedRank, 0),
		subTestModel("gemini", "google", "gemini-4-hydrogen-high", AdvancedRank, 0),
		subTestModel("codex", "openai", "gpt-6.1-terra", AdvancedRank, 0),
	}
	arb := buildTestArbiter(accounts, windows, nil, nil, nil, now)
	cSub := arb.Choose(subModels, qa, AdvancedRank, nil)
	cProv := arb.Choose(provModels, qa, AdvancedRank, nil)
	if cSub == nil || cProv == nil || cSub.Model.Tool != cProv.Model.Tool || cSub.Model.ID != cProv.Model.ID {
		t.Fatalf("general choice mismatch: sub=%+v prov=%+v", cSub, cProv)
	}
	zdrArb := arb.ForProject(ProjectMarks{ClientZDR: true}, accounts)
	cSubZ := zdrArb.Choose(subModels, qa, AdvancedRank, nil)
	cProvZ := zdrArb.Choose(provModels, qa, AdvancedRank, nil)
	if cSubZ == nil || cProvZ == nil || cSubZ.Model.Tool != "claude-code" || cProvZ.Model.Tool != "claude-code" {
		t.Fatalf("ZDR choice mismatch: sub=%+v prov=%+v", cSubZ, cProvZ)
	}
}
