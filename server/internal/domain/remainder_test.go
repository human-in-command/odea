package domain

import (
	"testing"
	"time"
)

var pauseNow = time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)

func pausedAccount(tier BillingTier, unreadable bool) ToolAccount {
	caps := WriteAccountBackoff(nil, "", &AccountBackoff{N: 1, Until: pauseNow.Add(time.Hour), Reason: "usage limit"})
	return ToolAccount{ID: 4, Provider: "anthropic", BillingTier: tier, RemainderUnreadable: unreadable, Capabilities: caps}
}

func TestAPauseHoldsOnlyASubscriptionThatPauses(t *testing.T) {
	cases := map[string]struct {
		tier       BillingTier
		unreadable bool
		held       bool
	}{
		"free, read":       {BillingTierFree, false, true},
		"free, unreadable": {BillingTierFree, true, true},
		"paid, read":       {BillingTierPaid, false, false},
		"paid, unreadable": {BillingTierPaid, true, true},
		"local, read":      {BillingTierLocal, false, false},
		"local, unread":    {BillingTierLocal, true, false},
	}
	for name, tc := range cases {
		acc := pausedAccount(tc.tier, tc.unreadable)
		accounts := []ToolAccount{acc}
		if got := PausesOnRefusal(acc); got != tc.held {
			t.Errorf("%s: pauses = %v", name, got)
		}
		if got := len(QuotaPausedProviders(accounts, pauseNow)) > 0; got != tc.held {
			t.Errorf("%s: kept out of the choice = %v", name, got)
		}
		if got := len(BackoffQuotaWindows(accounts, pauseNow)) > 0; got != tc.held {
			t.Errorf("%s: shown as a full window = %v", name, got)
		}
		if got := CheckAccountNotExhausted(acc, "pi", "", nil, pauseNow) != nil; got != tc.held {
			t.Errorf("%s: named launch refused = %v", name, got)
		}
	}
}

func TestAStoredPauseFollowsWhatIsReadNow(t *testing.T) {
	acc := pausedAccount(BillingTierPaid, true)
	for _, unreadable := range []bool{true, false, true} {
		acc.RemainderUnreadable = unreadable
		if got := ActiveAccountBackoff(PauseCapabilities(acc), nil, pauseNow) != nil; got != unreadable {
			t.Errorf("unreadable %v: pause held = %v", unreadable, got)
		}
		if got := accountQuotaPaused(acc, nil, pauseNow); got != unreadable {
			t.Errorf("unreadable %v: relay held = %v", unreadable, got)
		}
	}
}

func TestRemainderReadable(t *testing.T) {
	declared := []byte(`{"present":{"odea/account.quota.read":{"via":"x"}}}`)
	cases := map[string]struct {
		acc                  ToolAccount
		shareRead, shareless bool
		want                 bool
	}{
		"a login never declared":     {ToolAccount{Provider: "anthropic"}, false, false, false},
		"a declared login":           {ToolAccount{Provider: "anthropic", Capabilities: declared}, false, false, true},
		"key nobody reads":           {ToolAccount{Provider: "anthropic", Type: "api"}, false, false, false},
		"declared reading":           {ToolAccount{Provider: "openrouter", Type: "api", Capabilities: declared}, false, false, true},
		"a share was read":           {ToolAccount{Provider: "anthropic", Type: "api"}, true, false, true},
		"a date with no share":       {ToolAccount{Provider: "xai", Capabilities: declared}, false, true, false},
		"a date, then a share":       {ToolAccount{Provider: "xai", Capabilities: declared}, true, true, true},
		"nothing declared, no share": {ToolAccount{Provider: "xai"}, false, false, false},
	}
	for name, tc := range cases {
		if got := RemainderReadable(tc.acc, tc.shareRead, tc.shareless); got != tc.want {
			t.Errorf("%s: readable = %v", name, got)
		}
	}
}

func TestABare429NeverPauses(t *testing.T) {
	for _, reason := range []string{"HTTP 429", "429 Too Many Requests", "rate limit exceeded"} {
		if IsFailureTriggeringBackoff(reason) {
			t.Errorf("%q pauses the subscription", reason)
		}
	}
}

func TestRelayTakesAnUnreadablePaidKey(t *testing.T) {
	key := AvailableModel{ID: "claude-sonnet-5-6", Tool: "pi", Account: "anthropic", ToolAccountID: 4, Rank: ExpertRank}
	key.LevelsServed = LevelsServedOf(ExpertRank, ExpertRank)
	key.LevelsServed.MarkComputed()
	arb := NewDefaultArbiter()
	arb.AccountTiers = map[string]BillingTier{key.DecisionKey(): BillingTierPaid}
	pick := func() bool {
		return arb.ChooseCreditSwitchTarget([]AvailableModel{key}, nil, nil, nil, ExpertRank, UnavailableCauseExhausted, pauseNow) != nil
	}
	if pick() {
		t.Fatal("a paid subscription with a readable remainder and no reading was taken")
	}
	arb.Unreadable = UnreadableRemainders([]ToolAccount{{ID: 4, Provider: "anthropic", RemainderUnreadable: true}})
	if !pick() {
		t.Fatal("the paid key with an unreadable remainder was not taken")
	}
}

func TestANoticeOfABare429DoesNotPauseAPaidKey(t *testing.T) {
	paid, free := pausedAccount(BillingTierPaid, true), pausedAccount(BillingTierFree, false)
	for detail, pauses := range map[string]bool{"": true, "credit balance is too low": true, "429 Too Many Requests": false, "rate_limit_error": false} {
		if got := NoticePauses(paid, detail); got != pauses {
			t.Errorf("paid key, %q: pauses = %v", detail, got)
		}
		if !NoticePauses(free, detail) {
			t.Errorf("free account, %q: no pause", detail)
		}
	}
}

func TestQuotaWindowReportsShare(t *testing.T) {
	t.Parallel()
	cases := []struct {
		source                       string
		hasUtil, hasReset            bool
		wantShareRead, wantShareless bool
	}{
		{"probe", true, true, true, false},
		{"probe", true, false, true, false},
		{"probe", false, true, false, true},
		{"probe", false, false, false, false},
		{"out_of_credit", true, true, false, false},
		{"backoff", true, true, false, false},
		{"backoff", false, true, false, false},
	}
	for _, tc := range cases {
		sr, sl := QuotaWindowReportsShare(tc.source, tc.hasUtil, tc.hasReset)
		if sr != tc.wantShareRead || sl != tc.wantShareless {
			t.Errorf("QuotaWindowReportsShare(%q, %v, %v) = (%v, %v), want (%v, %v)",
				tc.source, tc.hasUtil, tc.hasReset, sr, sl, tc.wantShareRead, tc.wantShareless)
		}
	}
}
