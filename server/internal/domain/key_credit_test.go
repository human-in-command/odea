package domain

import (
	"slices"
	"testing"
	"time"

	"odea/shared/apiv3"
)

func meteredKey() ToolAccount {
	return ToolAccount{ID: 2, Provider: "anthropic", Type: AccountTypeAPI, BillingTier: BillingTierPaid,
		UnusedCredit: apiv3.UnusedCreditLost, CreditPerMonthUSD: 100, CreditRenewsOn: "2027-02-01"}
}

func keySpending(model string, at time.Time, output int64) []UsageScreenSessionInput {
	account, tier := int64(2), apiv3.BillingTierPaid
	return []UsageScreenSessionInput{{ToolAccountID: &account, Tool: "pi", Provider: "anthropic", Model: &model, BillingTier: &tier,
		CostMinutes: []UsageCostMinute{{Minute: at, Output: output}}}}
}

func TestCreditPeriodKeepsTheStatedDay(t *testing.T) {
	day := func(month time.Month, number int) time.Time {
		return time.Date(2027, month, number, 0, 0, 0, 0, time.UTC)
	}
	for _, step := range []struct {
		renews          string
		now, start, end time.Time
	}{
		{"2027-01-31", day(2, 10), day(1, 31), day(2, 28)},
		{"2027-01-31", day(2, 28), day(2, 28), day(3, 31)},
		{"2027-01-31", day(4, 2), day(3, 31), day(4, 30)},
		{"2027-01-30", day(3, 1), day(2, 28), day(3, 30)},
		{"2027-01-29", day(2, 28), day(2, 28), day(3, 29)},
		{"2027-03-15", day(1, 2), time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC), day(1, 15)},
	} {
		start, end, ok := CreditPeriod(step.renews, step.now, nil)
		if !ok || !start.Equal(step.start) || !end.Equal(step.end) {
			t.Errorf("%s at %s: %s to %s, want %s to %s", step.renews, step.now, start, end, step.start, step.end)
		}
	}
}

func TestKeyCreditIsNeverZeroByDefault(t *testing.T) {
	now := time.Date(2027, 1, 20, 12, 0, 0, 0, time.UTC)
	key := meteredKey()
	window, ok := KeyCreditWindow(key, keySpending("claude-sonnet-5-5", now.Add(-time.Hour), 1_000_000), now, nil)
	if !ok || window.Used == nil || *window.Used <= 0 || window.Source != QuotaSourceEstimate {
		t.Fatalf("a priced spending = %+v %v", window, ok)
	}
	if idle, ok := KeyCreditWindow(key, nil, now, nil); !ok || *idle.Used != 0 {
		t.Errorf("a key that spent nothing = %+v %v, want zero used", idle, ok)
	}
	if _, ok := KeyCreditWindow(key, keySpending("mystery-model-9", now.Add(-time.Hour), 1000), now, nil); ok {
		t.Error("spending without any known price is read as a share")
	}
	last := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	if before, ok := KeyCreditWindow(key, keySpending("claude-sonnet-5-5", last, 1_000_000), now, nil); !ok || *before.Used != 0 {
		t.Errorf("the spending of the period before is counted: %+v", before)
	}
	for name, change := range map[string]func(*ToolAccount){
		"no amount": func(acc *ToolAccount) { acc.CreditPerMonthUSD = 0 },
		"no date":   func(acc *ToolAccount) { acc.CreditRenewsOn = "" },
		"kept":      func(acc *ToolAccount) { acc.UnusedCredit = apiv3.UnusedCreditKept },
		"bills":     func(acc *ToolAccount) { acc.AtZero = apiv3.AtZeroBills },
	} {
		other := meteredKey()
		change(&other)
		if ids, _ := KeyCreditSpend([]ToolAccount{other}, now, nil); len(ids) != 0 {
			t.Errorf("%s: the spending of the key is read", name)
		}
	}
}

func TestAKeyTakesItsPlaceAmongThePaidSubscriptions(t *testing.T) {
	now := time.Date(2027, 1, 20, 12, 0, 0, 0, time.UTC)
	subscription := ToolAccount{ID: 1, Provider: "openai", Type: AccountTypeSubscription, BillingTier: BillingTierPaid}
	accounts := []ToolAccount{subscription, meteredKey()}
	models := []AvailableModel{
		{ID: "gpt-6.1-codex", Rank: StandardRank, Account: "openai", ToolAccountID: 1, Tool: "codex"},
		{ID: "claude-sonnet-5-5", Rank: StandardRank, Account: "anthropic", ToolAccountID: 2, Tool: "claude-code"},
	}
	reset := now.Add(3 * 24 * time.Hour)
	for _, step := range []struct {
		name              string
		keyUsed, subsUsed float64
		estimated         bool
		want              int64
	}{
		{"the key has more to lose", 10, 80, true, 2},
		{"the subscription has more to lose", 80, 10, true, 1},
		{"a nearly full key", 92, 80, true, 1},
		{"a full key", 100, 85, true, 1},
		{"a nearly full subscription", 80, 92, true, 2},
		{"spending not read", 10, 80, false, 1},
	} {
		week := step.subsUsed
		windows := []QuotaWindow{{ToolAccountID: 1, WindowName: "week", Utilization: &week, ResetsAt: &reset, MeasuredAt: now}}
		if step.estimated {
			used, limit := step.keyUsed, 100.0
			end := time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC)
			windows = append(windows, QuotaWindow{ToolAccountID: 2, WindowName: "credit", Utilization: &used, Used: &used, Limit: &limit,
				ResetsAt: &end, MeasuredAt: now, Source: QuotaSourceEstimate})
		}
		bySubscription := QuotasBySubscription(accounts, windows)
		readings := map[string]QuotaAccount{}
		for _, model := range models {
			readings[model.DecisionKey()] = BuildScopedQuotaAccount(model.Account, bySubscription[model.DecisionKey()], now)
		}
		arbiter := NewDefaultArbiter()
		arbiter.AccountTiers = BillingTiersOf(accounts)
		arbiter.ReadKeyFacts(accounts, windows)
		for name, choice := range map[string]*ArbitrationChoice{
			"launch":      arbiter.Choose(models, readings, StandardRank, nil),
			"replacement": arbiter.ChooseCreditSwitchTarget(models, readings, bySubscription, nil, StandardRank, UnavailableCauseExhausted, now),
		} {
			if choice == nil || choice.Model.ToolAccountID != step.want {
				t.Errorf("%s, %s: %+v, want account %d", step.name, name, choice, step.want)
			}
		}
	}
}

func TestAnEstimateNeverShowsAMoveJustMade(t *testing.T) {
	now := time.Date(2027, 1, 20, 12, 0, 0, 0, time.UTC)
	used := 10.0
	windows := []QuotaWindow{{ToolAccountID: 2, WindowName: "credit", Utilization: &used, MeasuredAt: now, Source: QuotaSourceEstimate}}
	if CreditTargetReady(windows, nil, now.Add(-time.Minute), now) {
		t.Error("a second agent is moved on the key before the cooldown ends")
	}
	if !CreditTargetReady(windows, nil, now.Add(-CreditTargetCooldown), now) {
		t.Error("the key is no target after the cooldown")
	}
}

func TestARefusalNearTheRenewal(t *testing.T) {
	key := meteredKey()
	long := func(now time.Time) AccountBackoff {
		return AccountBackoff{N: 5, Until: now.Add(24 * time.Hour), Reason: "insufficient credit"}
	}
	before := time.Date(2027, 1, 31, 20, 0, 0, 0, time.UTC)
	if got := PauseBeforeRenewal(key, long(before), before, nil); !got.Until.Equal(time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("a pause over the renewal ends at %s", got.Until)
	}
	after := time.Date(2027, 2, 1, 0, 5, 0, 0, time.UTC)
	if got := PauseBeforeRenewal(key, long(after), after, nil); !got.Until.Equal(long(after).Until) {
		t.Errorf("a refusal just after midnight waits until %s, want its own pause", got.Until)
	}
	stated := long(before)
	stated.Stated = true
	if got := PauseBeforeRenewal(key, stated, before, nil); !got.Until.Equal(stated.Until) {
		t.Errorf("a time the provider gave is moved to %s", got.Until)
	}
}

func TestAProposedKeyCreditKeepsTheRest(t *testing.T) {
	key := meteredKey()
	key.AtZero = apiv3.AtZeroStops
	current, asked, terms, ref := ProposedKeyCredit(key, apiv3.SubscriptionSettingCreditPerMonth, "250.50")
	if ref != nil || current != "100" || asked != "250.5" || *terms.CreditPerMonthUSD != 250.5 ||
		terms.CreditRenewsOn != nil || terms.AtZero != key.AtZero || terms.UnusedCredit != key.UnusedCredit {
		t.Errorf("amount: %q %q %+v %v", current, asked, terms, ref)
	}
	current, asked, terms, ref = ProposedKeyCredit(key, apiv3.SubscriptionSettingCreditRenewsOn, SettingNoValue)
	if ref != nil || current != "2027-02-01" || asked != SettingNoValue || *terms.CreditRenewsOn != "" {
		t.Errorf("date cleared: %q %q %+v %v", current, asked, terms, ref)
	}
	for setting, value := range map[apiv3.SubscriptionSetting]string{
		apiv3.SubscriptionSettingCreditPerMonth: "0", apiv3.SubscriptionSettingCreditRenewsOn: "31/01/2027",
	} {
		if _, _, _, ref := ProposedKeyCredit(key, setting, value); ref == nil {
			t.Errorf("%s accepts %q", setting, value)
		}
	}
	subscription := ToolAccount{Type: AccountTypeSubscription}
	if _, _, _, ref := ProposedKeyCredit(subscription, apiv3.SubscriptionSettingCreditPerMonth, "10"); ref == nil {
		t.Error("a subscription takes the facts of a key")
	}
}

func TestAKeyThatRenewsIsTriedOnceADay(t *testing.T) {
	waits := func(key ToolAccount, quiet time.Duration, tries int) (out []time.Duration) {
		now := time.Date(2027, 2, 5, 9, 0, 0, 0, time.UTC)
		var prev *AccountBackoff
		for range tries {
			pause := AdvancePause(key, prev, "usage limit reached", now, nil, nil)
			out = append(out, pause.Until.Sub(now)/time.Hour)
			prev, now = &pause, pause.Until.Add(quiet)
		}
		return out
	}
	if got := waits(meteredKey(), 0, 8); !slices.Equal(got, []time.Duration{1, 2, 4, 8, 16, 24, 24, 24}) {
		t.Errorf("a key that renews waits %v hours", got)
	}
	if got := waits(meteredKey(), 13*time.Hour, 8); !slices.Equal(got, []time.Duration{1, 2, 4, 8, 16, 24, 24, 24}) {
		t.Errorf("tried 13 hours after each pause, it waits %v hours", got)
	}
	undated := meteredKey()
	undated.CreditRenewsOn = ""
	if got := waits(undated, 0, 6); !slices.Equal(got, []time.Duration{1, 2, 4, 8, 8, 8}) {
		t.Errorf("a key with no renewal date waits %v hours", got)
	}

	renewal := time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)
	long := &AccountBackoff{N: 6, Until: renewal.Add(-3 * time.Hour), Reason: "usage limit reached", At: renewal.Add(-27 * time.Hour)}
	last := AdvancePause(meteredKey(), long, "usage limit reached", long.Until, nil, nil)
	if !last.Until.Equal(renewal) {
		t.Errorf("the pause ends on %s, past the renewal", last.Until)
	}
	if next := AdvancePause(meteredKey(), &last, "usage limit reached", renewal, nil, nil); next.Until.Sub(renewal) != time.Hour {
		t.Errorf("the first refusal of a new period waits %s", next.Until.Sub(renewal))
	}
}
