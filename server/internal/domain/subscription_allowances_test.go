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

func TestDualAllowancesFreeAndPaid(t *testing.T) {
	used := 15.0
	unit := AllowancePlanUnitPercent
	rem := 20.5
	acc := ToolAccount{
		ID:       42,
		Provider: "openrouter",
		Label:    "OpenRouter Dual",
		Type:     AccountTypeSubscription,
		Allowances: []SubscriptionAllowance{
			{Kind: AllowanceKindPlan, Payer: AllowancePayerFree, MeasureOrigin: AllowanceMeasureOriginRead, UsedShare: &used, UsedUnit: &unit},
			{Kind: AllowanceKindCredit, Payer: AllowancePayerPaid, MeasureOrigin: AllowanceMeasureOriginDeclared, RemainingAmount: &rem, Currency: "USD"},
		},
	}
	if got := EffectiveAccountBillingTier(acc); got != BillingTierFree {
		t.Fatalf("EffectiveAccountBillingTier(dual free+paid) = %q, want %q", got, BillingTierFree)
	}
	resolved := ResolveAccountAllowances(acc, nil, nil)
	if len(resolved) != 2 {
		t.Fatalf("ResolveAccountAllowances len = %d, want 2", len(resolved))
	}
	if resolved[0].Payer != AllowancePayerFree || resolved[1].Payer != AllowancePayerPaid {
		t.Fatalf("ResolveAccountAllowances payers = (%q, %q), want (free, paid)", resolved[0].Payer, resolved[1].Payer)
	}
}

func TestResolveAccountAllowancesLegacyAccounts(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	used := 40.0
	planAcc := ToolAccount{ID: 1, Provider: "anthropic", Type: AccountTypeSubscription, BillingTier: BillingTierPaid}
	gotPlan := ResolveAccountAllowances(planAcc, []QuotaWindow{{ToolAccountID: 1, WindowName: "week", Utilization: &used, MeasuredAt: now}}, nil)
	if len(gotPlan) != 1 || gotPlan[0].Kind != AllowanceKindPlan || gotPlan[0].Payer != AllowancePayerPaid || !gotPlan[0].MeasureKnown() {
		t.Fatalf("legacy plan allowance = %+v", gotPlan)
	}

	avail, maxS := 2, 4
	localAcc := ToolAccount{ID: 2, Provider: "local", Type: AccountTypeLocal, BillingTier: BillingTierLocal}
	gotLocal := ResolveAccountAllowances(localAcc, nil, []Installation{{
		Accounts: []InstallationAccount{{ToolAccountID: 2, AvailableSlots: &avail, MaxSlots: &maxS, MeasuredAt: &now}},
	}})
	if len(gotLocal) != 1 || gotLocal[0].Kind != AllowanceKindSlots || gotLocal[0].Payer != AllowancePayerFree || !gotLocal[0].MeasureKnown() {
		t.Fatalf("legacy local allowance = %+v", gotLocal)
	}
}
