package domain

import (
	"slices"
	"testing"
	"time"
)

func TestKnownQuotaKey(t *testing.T) {
	for model, want := range map[string]string{
		"gemini-3.1-pro": "gemini", "claude-opus-5": "claude-gpt",
		"": "", "auto": "", "a-model-nobody-declared": "",
	} {
		if got := KnownQuotaKey("google", model); got != want {
			t.Errorf("KnownQuotaKey(google, %q) = %q, want %q", model, got, want)
		}
	}
	if got := KnownQuotaKey("anthropic", "claude-opus-5"); got != "" {
		t.Errorf("a provider with one quota pauses the account, got %q", got)
	}
}

func quotaPausedAccount(now time.Time, quotas ...string) ToolAccount {
	acc := ToolAccount{ID: 1, Provider: "google", BillingTier: BillingTierFree}
	for _, quota := range quotas {
		acc.Capabilities = WriteAccountBackoff(acc.Capabilities, quota,
			&AccountBackoff{N: 1, Until: now.Add(time.Hour), Reason: "usage limit reached"})
	}
	return acc
}

func TestQuotaPauseHoldsOnlyItsQuota(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	gemini := AvailableModel{ID: "gemini-3.1-pro", Account: "google", ToolAccountID: 1}
	claude := AvailableModel{ID: "claude-opus-5", Account: "google", ToolAccountID: 1}
	for name, c := range map[string]struct {
		quota                  string
		geminiHeld, claudeHeld bool
	}{
		"gemini": {"gemini", true, false},
		"claude": {"claude-gpt", false, true},
		// The key older versions write holds the whole account.
		"whole account": {"", true, true},
	} {
		acc := quotaPausedAccount(now, c.quota)
		arb := NewDefaultArbiter()
		arb.QuotaPaused = QuotaPausedProviders([]ToolAccount{acc}, now)
		if arb.keepsOut(gemini) != c.geminiHeld || arb.keepsOut(claude) != c.claudeHeld {
			t.Errorf("%s: kept out gemini=%v claude=%v", name, arb.keepsOut(gemini), arb.keepsOut(claude))
		}
		windows := BackoffQuotaWindows([]ToolAccount{acc}, now)
		if len(windows) != 1 || windows[0].Scope != c.quota {
			t.Errorf("%s: windows = %+v", name, windows)
		}
		if got := CheckAccountNotExhausted(acc, "antigravity", claude.ID, nil, now) != nil; got != c.claudeHeld {
			t.Errorf("%s: claude launch refused = %v", name, got)
		}
	}
}

func TestSuccessLiftsOnlyItsQuota(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	caps, lifted := LiftPausesOnSuccess(quotaPausedAccount(now, "gemini", "claude-gpt").Capabilities, "gemini", false, true, now)
	if !lifted || ReadAccountBackoff(caps, "gemini") != nil || ReadAccountBackoff(caps, "claude-gpt") == nil {
		t.Errorf("lifted=%v caps=%s", lifted, caps)
	}
}

func TestEachQuotaHasItsOwnTrial(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	caps := quotaPausedAccount(now, "gemini", "claude-gpt").Capabilities
	later := now.Add(2 * time.Hour)
	held := withQuotaTrial(caps, "gemini", later.Add(TrialWindow))
	if !TrialHeld(held, "gemini", later) || TrialHeld(held, "claude-gpt", later) {
		t.Errorf("caps=%s", held)
	}
	if got := ClaimableTrials(held, "claude-gpt", later); len(got) != 1 || got[0] != "claude-gpt" {
		t.Errorf("claimable = %v", got)
	}
}

func withQuotaTrial(caps []byte, quota string, until time.Time) []byte {
	root := rawObject(caps)
	quotas := rawObject(root[QuotaPauseKey])
	entry := rawObject(quotas[quota])
	entry[TrialKey] = storedValue(map[string]string{"until": until.Format(time.RFC3339Nano)})
	quotas[quota] = storedValue(entry)
	root[QuotaPauseKey] = storedValue(quotas)
	return storedValue(root)
}

func TestQuotaFailureEndsTheAccountTrial(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	ended := AccountBackoff{N: 1, Until: now.Add(-time.Minute), Reason: "usage limit reached"}
	caps := rawObject(WriteAccountBackoff(nil, "", &ended))
	caps[TrialKey] = storedValue(map[string]string{"until": now.Add(TrialWindow).Format(time.RFC3339Nano)})
	next := AdvanceAccountBackoff(nil, "usage limit reached", now, nil)
	got := WriteAccountBackoff(storedValue(caps), "gemini", &next)
	if TrialHeld(got, "", now) || ReadAccountBackoff(got, "") == nil {
		t.Fatalf("caps=%s", got)
	}
	if claim := ClaimableTrials(got, "claude-gpt", now); len(claim) != 1 || claim[0] != "" {
		t.Errorf("claimable = %v, want the account's trial", claim)
	}
}

func TestStoredChoiceIsRearbitratedForItsQuotaOnly(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	acc := quotaPausedAccount(now, "gemini")
	for _, accountID := range []*int64{nil, &acc.ID} {
		for model, want := range map[string]bool{"claude-opus-5": false, "gemini-3.1-pro": true} {
			got := StoredChoiceNeedsArbitration(ChoiceOdea, accountID, "google", "antigravity", model, []ToolAccount{acc}, now)
			if got != want {
				t.Errorf("%s, known account %v: got %v, want %v", model, accountID != nil, got, want)
			}
		}
	}
}

func TestCreditTargetsKeepsTheOpenQuotaOfAPausedAccount(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	from, other := int64(9), quotaPausedAccount(now, "gemini")
	accounts := []ToolAccount{{ID: from, Provider: "google"}, other}
	insts := []Installation{{ID: 1, MachineID: 5, Tool: "antigravity", ToolAccountID: &from,
		Accounts: []InstallationAccount{{ToolAccountID: from}, {ToolAccountID: other.ID}}}}
	targets := NewCreditTargets(accounts, insts, SessionCreditAccount{from, "google", CreditBasisAccount},
		[]string{"", "claude-gpt"}, UnavailableCauseExhausted, nil, NewCreditBoard(accounts, nil, nil, now), now)
	for model, want := range map[string]bool{"claude-opus-5": true, "gemini-3.1-pro": false} {
		got := targets.AccountsForModel(targets.Installations[0], AvailableModel{ID: model, Tool: "antigravity", Account: "google"})
		if slices.ContainsFunc(got, func(a ToolAccount) bool { return a.ID == other.ID }) != want {
			t.Errorf("%s: accounts = %v, paused account wanted: %v", model, got, want)
		}
	}
}
