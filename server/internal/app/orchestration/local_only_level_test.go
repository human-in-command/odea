package orchestration

import (
	"testing"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
)

// On a machine that has only the local model, a launch at standard does not fail: it
// falls back to the local model, which serves basic, and says why in one short
// sentence: no model of the level is offered on this machine.
func TestLocalOnlyMachineFallsBackToBasicAtStandard(t *testing.T) {
	now := time.Date(2026, 1, 8, 12, 0, 0, 0, time.UTC)
	opencodeID, localID := int64(601), int64(602)
	b := &arbitrationBoard{
		now:      now,
		arb:      domain.NewDefaultArbiter(),
		accounts: map[string]domain.QuotaAccount{},
		toolAccounts: []domain.ToolAccount{
			{ID: opencodeID, Provider: "opencode", Label: "OpenCode Zen", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierFree},
			{ID: localID, Provider: "local", Label: "Local endpoint", Type: domain.AccountTypeLocal, BillingTier: domain.BillingTierLocal},
		},
	}
	b.arb.AccountTiers = domain.BillingTiersOf(b.toolAccounts)
	insts := []domain.Installation{{
		Tool:          "opencode",
		ToolAccountID: &localID,
		Capabilities:  []byte(`{"models":["ep0/qwen4-35b-a3b"]}`),
		Accounts:      []domain.InstallationAccount{{ToolAccountID: localID, Models: []byte(`["ep0/qwen4-35b-a3b"]`)}},
	}}
	b.catalog = domain.ExpandLocalGridModels(domain.ModelsFor(insts), b.toolAccounts)
	b.models = shared.ResolveArbitrableModelsForAccounts(insts, b.toolAccounts, nil, nil)

	if choice, _ := b.pick(domain.BasicRank); choice == nil || choice.Model.ID != "ep0/qwen4-35b-a3b" {
		t.Fatalf("basic = %+v, want the local model", choice)
	}
	choice, reason := b.pick(domain.StandardRank)
	if choice == nil || choice.Model.ID != "ep0/qwen4-35b-a3b" || reason != "fallback" {
		t.Fatalf("standard = %+v (%s), want the local model as a fallback", choice, reason)
	}
	// no model of the level is offered on the machine: one short sentence, no list.
	if choice.Unavailable != "no model of this level on this machine" {
		t.Fatalf("the fallback does not say why: %q", choice.Unavailable)
	}
	fb := domain.NewLevelFallback(domain.StandardRank, choice.Model.Tool, choice.Model.ID, "", nil, nil, choice.Unavailable)
	if fb == nil || fb.Obtained != "basic" || fb.Requested != "standard" || fb.Reason == "" {
		t.Fatalf("level fallback = %+v, want standard requested, basic obtained, with a reason", fb)
	}
	if line := fb.Line(); line != "Level standard requested, basic obtained: no model of this level on this machine." {
		t.Fatalf("line = %q, want the short sentence naming both levels", line)
	}
}

// A level whose models are all saturated is still served by its best one, but
// the pick states no "level unavailable" reason in Unavailable: launches that
// read it (effort kept on a continuation, marks) are unchanged. The reason a
// wake needs is carried apart, in SaturatedReason.
func TestPickSaturatedBestQuotaLeavesUnavailableEmpty(t *testing.T) {
	now := time.Date(2026, 1, 8, 12, 0, 0, 0, time.UTC)
	b := levelsPanelBoard(now, map[string]float64{"anthropic": 100, "google": 100, "zai": 100})

	// Only the saturated subscriptions are offered.
	var offered []domain.AvailableModel
	for _, m := range b.models {
		if m.Account == "anthropic" {
			offered = append(offered, m)
		}
	}
	b.models = offered
	choice, reason := b.pick(domain.StandardRank)
	if choice == nil || reason != "saturated_best_quota" {
		t.Fatalf("pick = %+v (%s), want a saturated best-quota pick", choice, reason)
	}
	if !choice.Saturated || choice.Unavailable != "" {
		t.Fatalf("saturated pick = Saturated %v, Unavailable %q; want true and empty", choice.Saturated, choice.Unavailable)
	}
}
