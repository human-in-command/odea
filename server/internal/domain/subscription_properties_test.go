package domain

import (
	"testing"
	"time"
)

var propertiesNow = time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)

func declaredAccount(id int64, provider string) ToolAccount {
	return ToolAccount{ID: id, Provider: provider, Type: AccountTypeSubscription, BillingTier: BillingTierPaid,
		Capabilities: []byte(`{"present":{"odea/account.quota.read":{}}}`)}
}

func silentAccount(id int64, provider string) ToolAccount {
	return ToolAccount{ID: id, Provider: provider, Type: AccountTypeSubscription, BillingTier: BillingTierPaid, RemainderUnreadable: true}
}

func TestPropertiesOfEveryRemainderAndReturnTime(t *testing.T) {
	ahead := propertiesNow.Add(time.Hour)
	half := 50.0
	for _, readable := range []bool{true, false} {
		for _, known := range []bool{true, false} {
			acc, want := silentAccount(1, "openai"), RemainderIsNotReadable
			var windows []QuotaWindow
			if readable {
				windows = append(windows, QuotaWindow{ToolAccountID: 1, Utilization: &half})
				acc.RemainderUnreadable, want = false, RemainderIsReadable
			}
			wantReturn := ReturnTimeNotKnown
			if known {
				windows = append(windows, QuotaWindow{ToolAccountID: 1, Utilization: &half, ResetsAt: &ahead, Source: QuotaSourceOutOfCredit})
				wantReturn = ReturnTimeKnown
			}
			got := PropertiesOf(acc, windows, propertiesNow)
			if got.Remainder != want || got.ReturnTime != wantReturn {
				t.Errorf("readable %v, known %v: properties = %+v", readable, known, got)
			}
			if PausesOnRefusal(acc) == readable {
				t.Errorf("readable %v, known %v: pauses = %v", readable, known, !readable)
			}
		}
	}
}

func TestStandingProperties(t *testing.T) {
	cases := map[string]struct {
		acc  ToolAccount
		want SubscriptionProperties
	}{
		"paid with retention": {ToolAccount{ZDR: ZDRMarkYes},
			SubscriptionProperties{RemainderIsNotReadable, ReturnTimeNotKnown, PricePaid, RunsOnProvider, ChoiceAutomatic, RetentionGuaranteed}},
		"free and manual": {ToolAccount{BillingTier: BillingTierFree, ManualOnly: true, ZDR: ZDRMarkYes},
			SubscriptionProperties{RemainderIsNotReadable, ReturnTimeNotKnown, PriceFree, RunsOnProvider, ChoiceManual, RetentionNotGuaranteed}},
		"on the machine": {ToolAccount{BillingTier: BillingTierLocal},
			SubscriptionProperties{RemainderIsNotReadable, ReturnTimeNotKnown, PriceFree, RunsOnMachine, ChoiceAutomatic, RetentionNotGuaranteed}},
	}
	for name, tc := range cases {
		if got := PropertiesOf(tc.acc, nil, propertiesNow); got != tc.want {
			t.Errorf("%s: properties = %+v", name, got)
		}
	}
}

func TestASubscriptionTurningReadableChangesItsBehavior(t *testing.T) {
	half := 50.0
	sibling, acc := declaredAccount(2, "anthropic"), silentAccount(1, "openai")
	for _, readable := range []bool{false, true} {
		var windows []QuotaWindow
		if readable {
			windows = []QuotaWindow{{ToolAccountID: 1, Utilization: &half}}
			acc.RemainderUnreadable = !RemainderReadable(acc, true, false)
		}
		unknown := UnknownFillings([]ToolAccount{acc, sibling}, windows, propertiesNow)
		if unknown[SubscriptionKey(1, "openai")] == readable {
			t.Errorf("readable %v: launch keeps it out = %v", readable, !readable)
		}
		if PausesOnRefusal(acc) == readable {
			t.Errorf("readable %v: pauses = %v", readable, !readable)
		}
		if UnreadableRemainders([]ToolAccount{acc})[SubscriptionKey(1, "openai")] == readable {
			t.Errorf("readable %v: relay takes it without a reading = %v", readable, !readable)
		}
	}
}

func TestOnlyAUsableSubscriptionCountsAsKnown(t *testing.T) {
	silent := []ToolAccount{silentAccount(1, "openai"), silentAccount(2, "mistral")}
	ended := propertiesNow
	for name, change := range map[string]func(*ToolAccount){
		"usable":    func(*ToolAccount) {},
		"manual":    func(acc *ToolAccount) { acc.ManualOnly = true },
		"suspended": func(acc *ToolAccount) { acc.Suspended = true },
		"ended":     func(acc *ToolAccount) { acc.EndedAt = &ended },
		"no key": func(acc *ToolAccount) {
			acc.CredentialCustody, acc.CredentialState = CredentialCustodyOdeaManaged, CredentialStateAbsent
		},
	} {
		sibling := declaredAccount(3, "anthropic")
		change(&sibling)
		unknown := UnknownFillings(append([]ToolAccount{sibling}, silent...), nil, propertiesNow)
		if got := unknown[SubscriptionKey(1, "openai")]; got != (name == "usable") {
			t.Errorf("%s sibling: the silent one is kept out = %v", name, got)
		}
	}
}

func TestSilentPaidSubscriptionsTakeOverFromEachOther(t *testing.T) {
	accounts := []ToolAccount{silentAccount(1, "openai"), silentAccount(2, "mistral")}
	models := []AvailableModel{
		{ID: "gpt-y", Tool: "codex", Account: "openai", ToolAccountID: 1, Rank: StandardRank},
		{ID: "mistral-y", Tool: "vibe", Account: "mistral", ToolAccountID: 2, Rank: StandardRank},
	}
	pause := WriteAccountBackoff(nil, "", &AccountBackoff{N: 1, Until: propertiesNow.Add(time.Hour), Reason: "usage limit"})
	picked := func() int64 {
		arb := NewDefaultArbiter()
		arb.Unknown = UnknownFillings(accounts, nil, propertiesNow)
		arb.QuotaPaused = QuotaPausedProviders(accounts, propertiesNow)
		if choice := arb.Choose(models, nil, StandardRank, nil); choice != nil {
			return choice.Model.ToolAccountID
		}
		return 0
	}
	first := picked()
	if first == 0 {
		t.Fatal("none taken while no filling is known")
	}
	accounts[first-1].Capabilities = pause
	second := picked()
	if second == 0 || second == first {
		t.Fatalf("after the refusal of %d, took %d", first, second)
	}
	accounts[second-1].Capabilities = pause
	if got := picked(); got != 0 {
		t.Fatalf("both refused, still took %d", got)
	}
	for _, acc := range accounts {
		if CheckAccountNotExhausted(acc, "codex", "", nil, propertiesNow) == nil {
			t.Errorf("account %d: a named launch is not refused", acc.ID)
		}
	}
}
