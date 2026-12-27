package domain

import (
	"testing"
	"time"

	"odea/shared/apiv3"
)

func TestAllowanceClosedLists(t *testing.T) {
	if got := apiv3.AllAllowanceKinds(); len(got) != 3 {
		t.Fatalf("AllAllowanceKinds() len = %d, want 3", len(got))
	}
	if got := apiv3.AllAllowancePayers(); len(got) != 2 {
		t.Fatalf("AllAllowancePayers() len = %d, want 2", len(got))
	}
	if got := apiv3.AllAllowanceMeasureOrigins(); len(got) != 3 {
		t.Fatalf("AllAllowanceMeasureOrigins() len = %d, want 3", len(got))
	}
	if got := apiv3.AllAllowancePlanUnits(); len(got) != 3 {
		t.Fatalf("AllAllowancePlanUnits() len = %d, want 3", len(got))
	}
	if k, ok := apiv3.ParseAllowanceKind(" SLOTS "); !ok || k != AllowanceKindSlots {
		t.Fatalf("ParseAllowanceKind(SLOTS) = (%q, %v), want (slots, true)", k, ok)
	}
	if _, ok := apiv3.ParseAllowanceKind("local"); ok {
		t.Fatal("ParseAllowanceKind(local) = true, want false")
	}
	if p, ok := apiv3.ParseAllowancePayer("FREE"); !ok || p != AllowancePayerFree {
		t.Fatalf("ParseAllowancePayer(FREE) = (%q, %v), want (free, true)", p, ok)
	}
	if _, ok := apiv3.ParseAllowancePayer("local"); ok {
		t.Fatal("ParseAllowancePayer(local) = true, want false")
	}
	if o, ok := apiv3.ParseAllowanceMeasureOrigin("Computed"); !ok || o != AllowanceMeasureOriginComputed {
		t.Fatalf("ParseAllowanceMeasureOrigin(Computed) = (%q, %v), want (computed, true)", o, ok)
	}
}

func TestFreeRemoteSlotsSubscriptionNotTreatedAsLocal(t *testing.T) {
	avail := 4
	maxSlots := 8
	remoteFreeSlots := ToolAccount{
		ID:       10,
		Provider: "remote-gw",
		Label:    "Remote Free Gateway",
		Type:     AccountTypeSubscription,
		Allowances: []SubscriptionAllowance{{
			QuotaKey:       "slots",
			Kind:           AllowanceKindSlots,
			Payer:          AllowancePayerFree,
			MeasureOrigin:  AllowanceMeasureOriginRead,
			AvailableSlots: &avail,
			MaxSlots:       &maxSlots,
		}},
	}
	if got := EffectiveAccountBillingTier(remoteFreeSlots); got != BillingTierFree {
		t.Fatalf("EffectiveAccountBillingTier(remote free slots) = %q, want %q", got, BillingTierFree)
	}
	tiers := BillingTiersOf([]ToolAccount{remoteFreeSlots})
	if tiers["remote-gw"] != BillingTierFree {
		t.Fatalf("BillingTiersOf[remote-gw] = %q, want %q", tiers["remote-gw"], BillingTierFree)
	}
	unavail := LocalUnavailableOf(nil, []ToolAccount{remoteFreeSlots}, nil)
	if len(unavail) != 0 {
		t.Fatalf("LocalUnavailableOf(remote free slots) = %v, want empty", unavail)
	}
}

func TestAllowanceMeasureKnownNeverAssumesZero(t *testing.T) {
	unknownPlan := SubscriptionAllowance{Kind: AllowanceKindPlan, Payer: AllowancePayerPaid, MeasureOrigin: AllowanceMeasureOriginRead}
	if unknownPlan.MeasureKnown() {
		t.Fatal("unknown plan MeasureKnown() = true, want false")
	}
	unknownCredit := SubscriptionAllowance{Kind: AllowanceKindCredit, Payer: AllowancePayerPaid, MeasureOrigin: AllowanceMeasureOriginDeclared}
	if unknownCredit.MeasureKnown() {
		t.Fatal("unknown credit MeasureKnown() = true, want false")
	}
	unknownSlots := SubscriptionAllowance{Kind: AllowanceKindSlots, Payer: AllowancePayerFree, MeasureOrigin: AllowanceMeasureOriginRead}
	if unknownSlots.MeasureKnown() {
		t.Fatal("unknown slots MeasureKnown() = true, want false")
	}
	zero := 0.0
	knownPlan := SubscriptionAllowance{Kind: AllowanceKindPlan, Payer: AllowancePayerPaid, MeasureOrigin: AllowanceMeasureOriginRead, UsedShare: &zero}
	if !knownPlan.MeasureKnown() {
		t.Fatal("explicit 0% plan MeasureKnown() = false, want true")
	}
}

func TestDualAllowancesMixedFreeAndPaidAccountStaysPaid(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	used := 15.0
	rem := 20.5
	acc := ToolAccount{
		ID:                  42,
		Provider:            "openrouter",
		Label:               "OpenRouter Dual",
		Type:                AccountTypeSubscription,
		BillingTierOverride: BillingTierFree,
		Allowances: []SubscriptionAllowance{
			{QuotaKey: "free_pool", Kind: AllowanceKindPlan, Payer: AllowancePayerFree, MeasureOrigin: AllowanceMeasureOriginRead},
			{QuotaKey: "paid_credit", Kind: AllowanceKindCredit, Payer: AllowancePayerPaid, MeasureOrigin: AllowanceMeasureOriginDeclared, RemainingAmount: &rem, Currency: "USD"},
		},
	}
	if got := DerivedBillingTierFromAllowances(acc); got != BillingTierPaid {
		t.Fatalf("DerivedBillingTierFromAllowances(mixed free+paid) = %q, want %q", got, BillingTierPaid)
	}
	resolved := ResolveAccountAllowances(acc, []QuotaWindow{{
		ToolAccountID: 42,
		Scope:         "free_pool",
		WindowName:    "day",
		Utilization:   &used,
		MeasuredAt:    now,
	}}, nil, now)
	if len(resolved) != 2 {
		t.Fatalf("ResolveAccountAllowances len = %d, want 2", len(resolved))
	}
	if resolved[0].Payer != AllowancePayerFree || resolved[0].UsedShare == nil || *resolved[0].UsedShare != 15.0 || resolved[0].WindowName != "day" {
		t.Fatalf("resolved[0] = %+v, want free plan enriched from QuotaWindow", resolved[0])
	}
	if resolved[1].Payer != AllowancePayerPaid || resolved[1].RemainingAmount == nil || *resolved[1].RemainingAmount != 20.5 {
		t.Fatalf("resolved[1] = %+v, want paid credit preserved even with override=free", resolved[1])
	}
}

func TestResolveAccountAllowancesWindowSelectionAndExpiry(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	u5h, uWeek := 72.0, 35.0
	res5h := now.Add(2 * time.Hour)
	resWeek := now.Add(48 * time.Hour)
	acc := ToolAccount{ID: 5, Provider: "anthropic", Type: AccountTypeSubscription, BillingTier: BillingTierPaid}

	// 5h and week measured at the same instant: most utilized wins.
	got := ResolveAccountAllowances(acc, []QuotaWindow{
		{ToolAccountID: 5, Scope: "", WindowName: "week", Utilization: &uWeek, ResetsAt: &resWeek, MeasuredAt: now},
		{ToolAccountID: 5, Scope: "", WindowName: "5h", Utilization: &u5h, ResetsAt: &res5h, MeasuredAt: now},
	}, nil, now)
	if len(got) != 1 || got[0].WindowName != "5h" || *got[0].UsedShare != 72.0 {
		t.Fatalf("most-used selection = %+v, want 5h at 72.0", got)
	}

	// Equal utilization: later ResetsAt wins; equal ResetsAt: WindowName asc wins.
	uTie := 50.0
	gotTie := ResolveAccountAllowances(acc, []QuotaWindow{
		{ToolAccountID: 5, Scope: "", WindowName: "5h", Utilization: &uTie, ResetsAt: &res5h, MeasuredAt: now},
		{ToolAccountID: 5, Scope: "", WindowName: "week", Utilization: &uTie, ResetsAt: &resWeek, MeasuredAt: now},
	}, nil, now)
	if len(gotTie) != 1 || gotTie[0].WindowName != "week" {
		t.Fatalf("tie-breaker ResetsAt = %+v, want week", gotTie)
	}

	// Expired 100% window is ignored when now is past ResetsAt.
	expiredAt := now.Add(-time.Minute)
	uFull := 100.0
	gotExp := ResolveAccountAllowances(acc, []QuotaWindow{
		{ToolAccountID: 5, Scope: "", WindowName: "5h", Utilization: &uFull, ResetsAt: &expiredAt, MeasuredAt: now.Add(-time.Hour)},
		{ToolAccountID: 5, Scope: "", WindowName: "week", Utilization: &uWeek, ResetsAt: &resWeek, MeasuredAt: now},
	}, nil, now)
	if len(gotExp) != 1 || gotExp[0].WindowName != "week" || *gotExp[0].UsedShare != 35.0 {
		t.Fatalf("expired window ignored = %+v, want week at 35.0", gotExp)
	}

	// Percentage window always beats a balance/solde window regardless of order.
	pctVal, balVal := 90.0, 120.0
	pctWin := QuotaWindow{ToolAccountID: 5, Scope: "", WindowName: "week", Utilization: &pctVal, ResetsAt: &resWeek, MeasuredAt: now}
	balWin := QuotaWindow{ToolAccountID: 5, Scope: "", WindowName: "solde", Utilization: &balVal, MeasuredAt: now}
	for _, pair := range [][]QuotaWindow{{pctWin, balWin}, {balWin, pctWin}} {
		gotPct := ResolveAccountAllowances(acc, pair, nil, now)
		if len(gotPct) != 1 || gotPct[0].Kind != AllowanceKindPlan || gotPct[0].WindowName != "week" || *gotPct[0].UsedShare != 90.0 {
			t.Fatalf("pct vs balance = %+v, want week plan at 90.0", gotPct)
		}
	}
}

func TestReadCreditOverwritesStoredAmountAndExpiry(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	oldRem, freshRem := 50.0, 12.25
	oldExp := now.Add(24 * time.Hour)
	freshExp := now.Add(72 * time.Hour)
	acc := ToolAccount{
		ID:       8,
		Provider: "openrouter",
		Type:     AccountTypeAPI,
		Allowances: []SubscriptionAllowance{{
			QuotaKey:        "credit",
			Kind:            AllowanceKindCredit,
			Payer:           AllowancePayerPaid,
			MeasureOrigin:   AllowanceMeasureOriginRead,
			RemainingAmount: &oldRem,
			ExpiresAt:       &oldExp,
		}},
	}
	got := ResolveAccountAllowances(acc, []QuotaWindow{{
		ToolAccountID: 8,
		Scope:         "credit",
		WindowName:    "balance",
		Utilization:   &freshRem,
		ResetsAt:      &freshExp,
		MeasuredAt:    now,
	}}, nil, now)
	if len(got) != 1 || got[0].RemainingAmount == nil || *got[0].RemainingAmount != 12.25 {
		t.Fatalf("credit RemainingAmount = %+v, want 12.25", got)
	}
	if got[0].ExpiresAt == nil || !got[0].ExpiresAt.Equal(freshExp) {
		t.Fatalf("credit ExpiresAt = %v, want %v", got[0].ExpiresAt, freshExp)
	}
}

func TestResolveAccountAllowancesMissingQuotaKeyStaysUnknown(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	uOther := 80.0
	acc := ToolAccount{
		ID:       9,
		Provider: "multi",
		Type:     AccountTypeSubscription,
		Allowances: []SubscriptionAllowance{{
			QuotaKey:      "missing_pool",
			Kind:          AllowanceKindPlan,
			Payer:         AllowancePayerPaid,
			MeasureOrigin: AllowanceMeasureOriginRead,
		}},
	}
	got := ResolveAccountAllowances(acc, []QuotaWindow{{
		ToolAccountID: 9,
		Scope:         "other_pool",
		WindowName:    "day",
		Utilization:   &uOther,
		MeasuredAt:    now,
	}}, nil, now)
	if len(got) != 1 || got[0].MeasureKnown() {
		t.Fatalf("missing quota_key must remain MeasureKnown() == false, got %+v", got)
	}
}

func TestResolveAccountAllowancesMultiScopeReserves(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	usedGemini, usedOther := 25.0, 60.0
	acc := ToolAccount{ID: 7, Provider: "google", Type: AccountTypeSubscription, BillingTier: BillingTierPaid}
	windows := []QuotaWindow{
		{ToolAccountID: 7, Scope: "claude-gpt", WindowName: "week", Utilization: &usedOther, MeasuredAt: now},
		{ToolAccountID: 7, Scope: "gemini", WindowName: "5h", Utilization: &usedGemini, MeasuredAt: now},
	}
	got := ResolveAccountAllowances(acc, windows, nil, now)
	if len(got) != 2 {
		t.Fatalf("ResolveAccountAllowances multi-scope len = %d, want 2", len(got))
	}
	if got[0].QuotaKey != "gemini" || *got[0].UsedShare != 25.0 || got[0].WindowName != "5h" {
		t.Fatalf("got[0] = %+v, want gemini with 25.0", got[0])
	}
	if got[1].QuotaKey != "claude-gpt" || *got[1].UsedShare != 60.0 || got[1].WindowName != "week" {
		t.Fatalf("got[1] = %+v, want claude-gpt with 60.0", got[1])
	}
}

func TestResolveAccountAllowancesLegacyAccounts(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	used := 40.0
	planAcc := ToolAccount{ID: 1, Provider: "anthropic", Type: AccountTypeSubscription, BillingTier: BillingTierPaid}
	gotPlan := ResolveAccountAllowances(planAcc, []QuotaWindow{{ToolAccountID: 1, WindowName: "week", Utilization: &used, MeasuredAt: now}}, nil, now)
	if len(gotPlan) != 1 || gotPlan[0].Kind != AllowanceKindPlan || gotPlan[0].Payer != AllowancePayerPaid || !gotPlan[0].MeasureKnown() {
		t.Fatalf("legacy plan allowance = %+v", gotPlan)
	}

	avail, maxS := 2, 4
	localAcc := ToolAccount{ID: 2, Provider: "local", Type: AccountTypeLocal, BillingTier: BillingTierLocal}
	gotLocal := ResolveAccountAllowances(localAcc, nil, []Installation{{
		Accounts: []InstallationAccount{{ToolAccountID: 2, AvailableSlots: &avail, MaxSlots: &maxS, MeasuredAt: &now}},
	}}, now)
	if len(gotLocal) != 1 || gotLocal[0].Kind != AllowanceKindSlots || gotLocal[0].Payer != AllowancePayerFree || !gotLocal[0].MeasureKnown() {
		t.Fatalf("legacy local allowance = %+v", gotLocal)
	}
}
