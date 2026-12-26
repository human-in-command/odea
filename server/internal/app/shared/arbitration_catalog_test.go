package shared

import (
	"strings"
	"testing"

	"odea/server/internal/domain"
)

// Known installations that are all suspended offer no candidate at all:
// arbitration must not fall back to the whole grid and pick a tool the
// machine does not have (#732). With no known installation the grid alone
// is offered, as before.
func TestResolveArbitrableModelsForAccountsKnownInstallationsSuspended(t *testing.T) {
	anthropicID, openaiID, googleID := int64(1), int64(2), int64(3)
	allSuspended := []domain.ToolAccount{
		{ID: anthropicID, Provider: "anthropic", Suspended: true},
		{ID: openaiID, Provider: "openai", Suspended: true},
		// An active subscription with no installation on this machine must
		// not revive a candidate either.
		{ID: googleID, Provider: "google"},
	}
	oneActive := []domain.ToolAccount{
		{ID: anthropicID, Provider: "anthropic", Suspended: true},
		{ID: openaiID, Provider: "openai"},
	}
	known := []domain.Installation{
		{ID: 10, MachineID: 7, Tool: "claude-code", ToolAccountID: &anthropicID},
		{ID: 11, MachineID: 7, Tool: "codex", ToolAccountID: &openaiID},
	}

	cases := []struct {
		name       string
		insts      []domain.Installation
		accounts   []domain.ToolAccount
		wantEmpty  bool
		wantID     string // a model that must be offered; "" when wantEmpty
		forbidTool string // no model of this tool may be offered; "" for none
	}{
		{
			name:      "every known installation suspended",
			insts:     known,
			accounts:  allSuspended,
			wantEmpty: true,
		},
		{
			name:     "no installation known",
			insts:    nil,
			accounts: nil,
			wantID:   "claude-sonnet-5-5",
		},
		{
			name:     "no installation known with accounts",
			insts:    nil,
			accounts: oneActive,
			wantID:   "claude-sonnet-5-5",
		},
		{
			name:       "at least one active installation",
			insts:      known,
			accounts:   oneActive,
			wantID:     "gpt-6.1-terra",
			forbidTool: "claude-code",
		},
		{
			name:     "a blank tool names no known installation",
			insts:    []domain.Installation{{ID: 12, MachineID: 7, Tool: "  "}},
			accounts: allSuspended,
			wantID:   "claude-sonnet-5-5",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			models := ResolveArbitrableModelsForAccounts(c.insts, c.accounts, nil, nil)
			if c.wantEmpty {
				if len(models) != 0 {
					t.Fatalf("models = %+v, want no candidate", models)
				}
				return
			}
			found := false
			for _, m := range models {
				if m.ID == c.wantID {
					found = true
				}
				if c.forbidTool != "" && strings.EqualFold(m.Tool, c.forbidTool) {
					t.Fatalf("model of suspended tool %q offered: %+v", c.forbidTool, m)
				}
			}
			if !found {
				t.Fatalf("models = %+v, want one with ID %q", models, c.wantID)
			}
		})
	}
}

// A local account (provider "local") serves the model IT declares on the
// installation, whatever the prefix: on a local subscription the prefix is
// the endpoint's id, not the provider's name. A model another account of
// the same tool declared — even with the same bare name — is never taken for
// the local one.
func TestLocalAccountResolvesItsOwnEndpointPrefixedDeclarations(t *testing.T) {
	localID := int64(401)
	orID := int64(402)
	accounts := []domain.ToolAccount{
		{ID: localID, Provider: "local", Label: "Local endpoint", Type: domain.AccountTypeLocal, BillingTier: domain.BillingTierLocal},
		{ID: orID, Provider: "openrouter", Label: "OpenRouter", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierFree},
	}
	insts := []domain.Installation{{
		Tool: "opencode",
		Accounts: []domain.InstallationAccount{
			{ToolAccountID: localID, Models: []byte(`["ep0/qwen4-35b-a3b"]`)},
			{ToolAccountID: orID, Models: []byte(`["openrouter/qwen4-35b-a3b"]`)},
		},
	}}
	models := ResolveArbitrableModelsForAccounts(insts, accounts, nil, nil)
	found := false
	for _, m := range models {
		if m.Account != "local" {
			continue
		}
		found = true
		if m.ID != "ep0/qwen4-35b-a3b" {
			t.Fatalf("local model resolved to %q, want the declared ep0/qwen4-35b-a3b (never the remote same-bare-name one)", m.ID)
		}
	}
	if !found {
		t.Fatalf("the local account's declared model is not offered at all: %+v", models)
	}

	// A local account that declares nothing gets nothing, even when another
	// account of the same tool declares a model with the same bare name.
	instsNoLocal := []domain.Installation{{
		Tool: "opencode",
		Accounts: []domain.InstallationAccount{
			{ToolAccountID: orID, Models: []byte(`["openrouter/qwen4-35b-a3b"]`)},
		},
	}}
	for _, m := range ResolveArbitrableModelsForAccounts(instsNoLocal, accounts, nil, nil) {
		if m.Account == "local" {
			t.Fatalf("a local account without declarations was offered %+v: the remote model was taken for the local one", m)
		}
	}
}

// fallbackAllowedModels has no declaration at all (no known installation): a
// local model is never offered there, bare grid id or endpoint-prefixed id —
// only a declaration by the local account itself admits one.
func TestFallbackAllowedModelsNeverOffersLocal(t *testing.T) {
	localProvs := map[string]bool{"local": true}
	catalog := []domain.AvailableModel{
		{ID: "qwen4-35b-a3b", Account: "local", Tool: "pi", Rank: 1},
		{ID: "ep0/qwen4-35b-a3b", Account: "local", Tool: "pi", Rank: 1},
		{ID: "claude-sonnet-5-5", Account: "anthropic", Tool: "claude-code", Rank: 1},
	}
	got := fallbackAllowedModels(catalog, localProvs)
	if len(got) != 1 || got[0].ID != "claude-sonnet-5-5" {
		t.Fatalf("fallbackAllowedModels = %+v, want only the non-local line", got)
	}

	// end to end: no installation, one local account (provider "local") — the
	// grid's local line is not offered
	localID := int64(501)
	accounts := []domain.ToolAccount{
		{ID: localID, Provider: "local", Type: domain.AccountTypeLocal, BillingTier: domain.BillingTierLocal},
	}
	for _, m := range ResolveArbitrableModelsForAccounts(nil, accounts, nil, nil) {
		if strings.EqualFold(m.Account, "local") {
			t.Fatalf("with no declaration a local model was offered: %+v", m)
		}
	}
}

func TestResolveArbitrableModelsForAccountsExpandsMultipleSubscriptions(t *testing.T) {
	accounts := []domain.ToolAccount{
		{ID: 10, Provider: "openrouter", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierPaid, Suspended: true},
		{ID: 20, Provider: "openrouter", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierPaid},
		{ID: 30, Provider: "openrouter", Type: domain.AccountTypeAPI, BillingTier: domain.BillingTierPaid},
	}
	insts := []domain.Installation{{
		ID: 1, MachineID: 7, Tool: "opencode",
		Accounts: []domain.InstallationAccount{
			{ToolAccountID: 10, Provider: "openrouter", Models: []byte(`["openrouter/openrouter/free"]`)},
			{ToolAccountID: 20, Provider: "openrouter", Models: []byte(`["openrouter/openrouter/free"]`)},
			{ToolAccountID: 30, Provider: "openrouter", Models: []byte(`["openrouter/openrouter/free"]`)},
		},
	}}
	got := ResolveArbitrableModelsForAccounts(insts, accounts, nil, nil)
	seen := make(map[int64]bool)
	for _, m := range got {
		if m.Tool == "opencode" && m.ID == domain.OpenRouterFreeRouter {
			seen[m.ToolAccountID] = true
		}
	}
	if seen[10] || !seen[20] || !seen[30] {
		t.Fatalf("seen ToolAccountIDs = %v, want 20 and 30 only (10 is suspended)", seen)
	}
}

func TestResolveArbitrableModelsIsolatesMultipleLocalEndpoints(t *testing.T) {
	accounts := []domain.ToolAccount{
		{ID: 401, Provider: "local", Type: domain.AccountTypeLocal, BillingTier: domain.BillingTierLocal},
		{ID: 402, Provider: "local", Type: domain.AccountTypeLocal, BillingTier: domain.BillingTierLocal},
	}
	insts := []domain.Installation{{
		ID: 1, MachineID: 7, Tool: "opencode",
		Accounts: []domain.InstallationAccount{
			{ToolAccountID: 401, Provider: "local", Models: []byte(`["ep1/qwen4-35b-a3b"]`)},
			{ToolAccountID: 402, Provider: "local", Models: []byte(`["ep2/qwen4-35b-a3b"]`)},
		},
	}}
	got := ResolveArbitrableModelsForAccounts(insts, accounts, nil, nil)
	byAcc := make(map[int64]string)
	for _, m := range got {
		if m.Account == "local" {
			byAcc[m.ToolAccountID] = m.ID
		}
	}
	if byAcc[401] != "ep1/qwen4-35b-a3b" || byAcc[402] != "ep2/qwen4-35b-a3b" {
		t.Fatalf("local resolved models by account = %v, want 401->ep1/qwen4-35b-a3b and 402->ep2/qwen4-35b-a3b", byAcc)
	}
}
