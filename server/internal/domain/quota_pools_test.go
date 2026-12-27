package domain

import (
	"slices"
	"testing"
	"time"
)

func poolWindow(scope, name string, used float64, resetsAt time.Time) QuotaWindow {
	return QuotaWindow{ToolAccountID: 7, Scope: scope, WindowName: name, Utilization: &used, ResetsAt: &resetsAt, MeasuredAt: resetsAt.Add(-time.Hour)}
}

func allowanceLines(allowances []SubscriptionAllowance) []string {
	var out []string
	for _, a := range allowances {
		out = append(out, a.QuotaKey+"/"+string(a.Kind)+"/"+string(AllowanceStateOf(a, false)))
	}
	return out
}

func TestResolveAccountAllowancesFollowsTheDeclaredQuotas(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	later, past := now.Add(time.Hour), now.Add(-time.Minute)
	cases := []struct {
		name     string
		provider string
		windows  []QuotaWindow
		want     []string
	}{
		{
			"an expired common window leaves one quota, not one per sub-limit", "anthropic",
			[]QuotaWindow{poolWindow("", "week", 40, past), poolWindow("opus", "week", 100, later), poolWindow("sonnet", "week", 10, later)},
			[]string{"/plan/unmeasured"},
		},
		{
			"a full sub-limit leaves the quota open", "anthropic",
			[]QuotaWindow{poolWindow("", "week", 40, later), poolWindow("opus", "week", 100, later)},
			[]string{"/plan/open"},
		},
		{
			"a window without scope counts in each quota", "google",
			[]QuotaWindow{poolWindow("", "5h", 95, later), poolWindow("claude-gpt", "week", 100, later)},
			[]string{"gemini/plan/nearly_full", "claude-gpt/plan/exhausted"},
		},
		{
			"an unmeasured quota is listed", "google",
			[]QuotaWindow{poolWindow("claude-gpt", "week", 10, later)},
			[]string{"gemini/plan/unmeasured", "claude-gpt/plan/open"},
		},
	}
	for _, c := range cases {
		acc := ToolAccount{ID: 7, Provider: c.provider, Type: AccountTypeSubscription}
		got := allowanceLines(ResolveAccountAllowances(acc, c.windows, nil, now))
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
		slices.Reverse(c.windows)
		if again := allowanceLines(ResolveAccountAllowances(acc, c.windows, nil, now)); !slices.Equal(again, c.want) {
			t.Errorf("%s, reversed windows: got %v, want %v", c.name, again, c.want)
		}
	}
}

func TestRecordedCreditReadsOnlyBalanceWindows(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	later := now.Add(time.Hour)
	acc := ToolAccount{ID: 7, Provider: "anthropic", Allowances: []SubscriptionAllowance{
		{Kind: AllowanceKindCredit, Payer: AllowancePayerPaid, MeasureOrigin: AllowanceMeasureOriginRead},
	}}
	percent := poolWindow("", "week", 80, later)
	got := ResolveAccountAllowances(acc, []QuotaWindow{percent}, nil, now)
	if got[0].RemainingAmount != nil {
		t.Fatalf("remaining amount = %v, read from a percentage window", *got[0].RemainingAmount)
	}
	got = ResolveAccountAllowances(acc, []QuotaWindow{percent, poolWindow("", "balance", 12, later)}, nil, now)
	if got[0].RemainingAmount == nil || *got[0].RemainingAmount != 12 {
		t.Fatalf("remaining amount = %v, want 12", got[0].RemainingAmount)
	}
}

func TestAccountQuotaKeysFollowTheAccountType(t *testing.T) {
	if got := AccountQuotaKeys(AccountTypeSubscription, "google"); !slices.Equal(got, []string{"gemini", "claude-gpt"}) {
		t.Errorf("subscription keys = %v", got)
	}
	if got := AccountQuotaKeys(AccountTypeAPI, "google"); !slices.Equal(got, []string{""}) {
		t.Errorf("API keys = %v", got)
	}
}

func TestQuotaWindowsAsDeclared(t *testing.T) {
	var windows []QuotaWindow
	for _, scope := range []string{"claude-gpt", "zeta", "gemini", "", "alpha"} {
		windows = append(windows, QuotaWindow{Scope: scope, WindowName: "week"})
	}
	var got []string
	for _, window := range QuotaWindowsAsDeclared(windows, AccountTypeSubscription, "google") {
		got = append(got, window.Scope)
	}
	if want := []string{"", "alpha", "zeta", "gemini", "claude-gpt"}; !slices.Equal(got, want) {
		t.Fatalf("scopes = %q, want %q", got, want)
	}
}
