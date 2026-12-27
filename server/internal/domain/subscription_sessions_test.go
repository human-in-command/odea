package domain

import "testing"

func TestSessionSubscriptionKeyPrefersAccountAndIsolatesSiblings(t *testing.T) {
	accA := int64(10)
	accB := int64(11)
	accC := int64(12)
	accounts := []ToolAccount{
		{ID: accA, Provider: "anthropic", Label: "Claude Max"},
		{ID: accB, Provider: "anthropic", Label: "Anthropic API"},
		{ID: accC, Provider: "google", Label: "Google"},
	}
	insts := []Installation{
		{MachineID: 1, Tool: "claude-code", ToolAccountID: &accA},
		{MachineID: 2, Tool: "claude-code", ToolAccountID: &accB},
		{MachineID: 3, Tool: "claude-code", Accounts: []InstallationAccount{
			{ToolAccountID: accA},
			{ToolAccountID: accB},
		}},
		{MachineID: 1, Tool: "gemini", ToolAccountID: &accC},
	}

	// Explicit tool_account_id always wins, even on a multi-account machine.
	if got := SessionSubscriptionKey(ArbitrationSession{
		Adapter: "claude-code", MachineID: 3, ToolAccountID: &accB,
	}, insts, accounts); got != SubscriptionKey(accB, "anthropic") {
		t.Fatalf("explicit account B = %q, want %q", got, SubscriptionKey(accB, "anthropic"))
	}
	if got := SessionSubscriptionKey(ArbitrationSession{
		Adapter: "claude-code", MachineID: 3, ToolAccountID: &accA,
	}, insts, accounts); got != SubscriptionKey(accA, "anthropic") {
		t.Fatalf("explicit account A = %q, want %q", got, SubscriptionKey(accA, "anthropic"))
	}

	// Legacy session without tool_account_id resolves unambiguously via machine installation.
	if got := SessionSubscriptionKey(ArbitrationSession{
		Adapter: "claude-code", MachineID: 1,
	}, insts, accounts); got != SubscriptionKey(accA, "anthropic") {
		t.Fatalf("legacy machine 1 = %q, want %q", got, SubscriptionKey(accA, "anthropic"))
	}
	if got := SessionSubscriptionKey(ArbitrationSession{
		Adapter: "claude-code", MachineID: 2,
	}, insts, accounts); got != SubscriptionKey(accB, "anthropic") {
		t.Fatalf("legacy machine 2 = %q, want %q", got, SubscriptionKey(accB, "anthropic"))
	}

	// Legacy session on an unbound machine with a single provider account attributes to that account.
	if got := SessionSubscriptionKey(ArbitrationSession{
		Adapter: "gemini", MachineID: 99,
	}, insts, accounts); got != SubscriptionKey(accC, "google") {
		t.Fatalf("legacy single-account provider = %q, want %q", got, SubscriptionKey(accC, "google"))
	}

	// Legacy session without tool_account_id on a multi-account machine never conflates siblings.
	if got := SessionSubscriptionKey(ArbitrationSession{
		Adapter: "claude-code", MachineID: 3,
	}, insts, accounts); got != "" {
		t.Fatalf("ambiguous legacy multi-account = %q, want empty", got)
	}
}

func TestExpandCatalogForInstallationsMultiSubscription(t *testing.T) {
	accA, accB, accC := int64(10), int64(11), int64(12)
	accounts := []ToolAccount{
		{ID: accA, Provider: "anthropic", Label: "Plan A"},
		{ID: accB, Provider: "anthropic", Label: "API B"},
		{ID: accC, Provider: "anthropic", Label: "API C"},
	}
	base := []AvailableModel{
		{ID: "claude-sonnet-5-5", Rank: StandardRank, Account: "anthropic", Tool: "claude-code"},
		{ID: "anthropic/claude-sonnet-5-5", Rank: StandardRank, Account: "anthropic", Tool: "opencode"},
		{ID: "gemini-4-neon-medium", Rank: StandardRank, Account: "google", Tool: "gemini"},
	}

	// Unbound: expands onto all 3 subscriptions of anthropic; provider with no account stays ToolAccountID=0.
	unbound := ExpandCatalogForAccounts(base, accounts)
	var ccIDs []int64
	googleZero := false
	for _, m := range unbound {
		if m.Tool == "claude-code" {
			ccIDs = append(ccIDs, m.ToolAccountID)
		}
		if m.Tool == "gemini" && m.ToolAccountID == 0 {
			googleZero = true
		}
	}
	if len(ccIDs) != 3 || ccIDs[0] != accA || ccIDs[1] != accB || ccIDs[2] != accC {
		t.Fatalf("unbound claude-code account IDs = %v, want [10 11 12]", ccIDs)
	}
	if !googleZero {
		t.Fatal("expected unowned provider model to stay ToolAccountID=0")
	}

	// Bound: claude-code bound only to A and B; opencode bound only to C.
	insts := []Installation{
		{Tool: "claude-code", Accounts: []InstallationAccount{{ToolAccountID: accA}, {ToolAccountID: accB}}},
		{Tool: "opencode", Accounts: []InstallationAccount{{ToolAccountID: accC}}},
	}
	bound := ExpandCatalogForInstallations(base, insts, accounts)
	ccIDs = nil
	var ocIDs []int64
	for _, m := range bound {
		switch m.Tool {
		case "claude-code":
			ccIDs = append(ccIDs, m.ToolAccountID)
		case "opencode":
			ocIDs = append(ocIDs, m.ToolAccountID)
		}
	}
	if len(ccIDs) != 2 || ccIDs[0] != accA || ccIDs[1] != accB {
		t.Fatalf("bound claude-code account IDs = %v, want [10 11]", ccIDs)
	}
	if len(ocIDs) != 1 || ocIDs[0] != accC {
		t.Fatalf("bound opencode account IDs = %v, want [12]", ocIDs)
	}
}
