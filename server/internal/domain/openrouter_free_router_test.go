package domain

import (
	"testing"
	"time"
)

func TestOfferModelAllowedAcceptsTheFreeRouter(t *testing.T) {
	for _, ok := range [][2]string{
		{"openrouter", "openrouter/google/gemma-4-31b-it:free"},
		{"openrouter", "nvidia/nemotron-3.5-super-vl:free"},
		{"OpenRouter", " OpenRouter/OpenRouter/Free "},
		{"anthropic", "claude-opus-5-5"},
		{"", "free"},
	} {
		if !OfferModelAllowed(ok[0], ok[1], AllowancePayerFree, AccessModeAPIKey) {
			t.Errorf("%s/%s refused", ok[0], ok[1])
		}
	}
	for _, no := range [][2]string{
		{"openrouter", "openrouter/openai/gpt-4o-mini"},
		{"openrouter", OpenRouterFreeRouter + "/paid"},
		{"openrouter", OpenRouterFreeRouter + ":paid"},
		{"openrouter", "free"}, // the name the grid gives it: what a machine declares completes it
		{"openrouter", ""},
	} {
		if OfferModelAllowed(no[0], no[1], AllowancePayerFree, AccessModeAPIKey) {
			t.Errorf("%s/%q accepted", no[0], no[1])
		}
	}
}

// Looked up scoped to its tool, not by file order: several tools list the router under the openrouter account.
// Kilo Gateway names its own router 'free' under the kilo account, so the bare name does not say which provider's router it is.
func freeRouterLine(t *testing.T) AvailableModel {
	t.Helper()
	for _, m := range ShippedModels() {
		if m.ID == "free" && m.Account == "openrouter" && m.Tool == "opencode" {
			return m
		}
	}
	t.Fatal("the shipped grid does not rank the free router under opencode")
	return AvailableModel{}
}

func TestShippedGridRanksTheFreeRouterAtStandard(t *testing.T) {
	line := freeRouterLine(t)
	if line.Tool != "opencode" || line.Account != "openrouter" || line.Rank != BasicRank || line.UpToRank != StandardRank || line.Effort != "" || line.SettingsID != "" {
		t.Fatalf("router line = %+v", line)
	}
	if !line.ServesRank(BasicRank) || !line.ServesRank(StandardRank) || line.ServesRank(AdvancedRank) {
		t.Fatalf("router line ServesRank mismatch: basic=%v standard=%v advanced=%v",
			line.ServesRank(BasicRank), line.ServesRank(StandardRank), line.ServesRank(AdvancedRank))
	}
	for _, m := range ShippedModels() {
		if m.Tool == "opencode" && m.Account == "openrouter" && m.ID != "free" {
			t.Errorf("another OpenRouter OpenCode line in the grid: %+v", m)
		}
	}
	for tool, want := range map[string]string{"opencode": "basic", "open-code": "basic", "open_code": "basic"} {
		if got := ResolveSessionLevel(tool, OpenRouterFreeRouter, "", nil, nil); got != want {
			t.Errorf("%s router = %q, want %q", tool, got, want)
		}
	}
	// The router has no effort variants: an effort changes nothing to its level.
	if got := ResolveSessionLevel("opencode", OpenRouterFreeRouter, "high", nil, nil); got != "basic" {
		t.Errorf("router at high = %q, want basic", got)
	}
	if got := ModelRank("opencode", OpenRouterFreeRouter); got != BasicRank {
		t.Errorf("router rank = %d, want %d", got, BasicRank)
	}
	if line, ok := gridLine("opencode", OpenRouterFreeRouter, ""); !ok || line.Tool != "opencode" {
		t.Errorf("the grid does not list the router under opencode: %+v ok=%v", line, ok)
	}
	moved := []LevelModelChoice{{Tool: "opencode", LevelRank: StandardRank, ModelID: "free"}}
	if got := ResolveSessionLevel("opencode", OpenRouterFreeRouter, "", moved, nil); got != "standard" {
		t.Errorf("router chosen for standard = %q", got)
	}
	off := []UserLevelOverride{{Tool: "opencode", ModelID: OpenRouterFreeRouter, Rank: 0}}
	if got := ResolveSessionLevel("opencode", OpenRouterFreeRouter, "", nil, off); got != "" {
		t.Errorf("a disabled router still has the level %q", got)
	}
}

func TestFreeRouterResolvesToWhatTheMachineDeclares(t *testing.T) {
	declared := []string{"openrouter/google/gemma-4-31b-it:free", OpenRouterFreeRouter}
	if got := ResolveOfferModel("free", declared); got != OpenRouterFreeRouter {
		t.Errorf("the router resolves to %q", got)
	}
	if got := ResolveOfferModel("free", declared[:1]); got != "" {
		t.Errorf("the router resolves to %q while no machine declares it", got)
	}
}

func TestFreeRouterIsOfStandardAndOnlyAFallbackAtBasic(t *testing.T) {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	router := freeRouterLine(t)
	router.ID = OpenRouterFreeRouter
	basic := AvailableModel{ID: "claude-haiku-5-5", Rank: BasicRank, Account: "anthropic", Tool: "claude-code"}
	sonnet := AvailableModel{ID: "claude-sonnet-5-5", Rank: StandardRank, Account: "anthropic", Tool: "claude-code"}
	accounts := func(anthropic, openrouter float64) map[string]QuotaAccount {
		return map[string]QuotaAccount{
			"anthropic":  {Provider: "anthropic", Quotas: map[string]float64{"5h": anthropic}, Now: now},
			"openrouter": {Provider: "openrouter", Quotas: map[string]float64{"day": openrouter}, Now: now},
		}
	}
	arb := NewDefaultArbiter()
	arb.AccountTiers = map[string]BillingTier{
		"openrouter": BillingTierFree,
		"anthropic":  BillingTierPaid,
	}
	models := []AvailableModel{basic, router}

	if c := arb.Choose(models, accounts(20, 10), StandardRank, nil); c == nil || c.Model.ID != OpenRouterFreeRouter {
		t.Fatalf("standard = %+v, want the router", c)
	}
	if c := arb.Choose(append(models, sonnet), accounts(20, 100), StandardRank, nil); c == nil || c.Model.ID != "claude-sonnet-5-5" {
		t.Fatalf("standard with OpenRouter saturated = %+v, want the Anthropic model", c)
	}
	if c := arb.Category(models, nil, BasicRank, nil); len(c) != 2 {
		t.Fatalf("basic candidates = %+v, want basic model and router", c)
	}
	if c := arb.Choose(models, accounts(20, 10), BasicRank, nil); c == nil || c.Model.ID != OpenRouterFreeRouter {
		t.Fatalf("basic = %+v, want the router", c)
	}
	if c := arb.Category(models, nil, AdvancedRank, nil); len(c) != 0 {
		t.Fatalf("advanced candidates = %+v, want none (openrouter free never serves advanced)", c)
	}
}

// OpenRouter does not guarantee zero data retention: the router follows its provider.
// It stays out of a project that requires it, by its folder or by the marks of a client project.
func TestFreeRouterStaysOutOfAProjectThatRequiresZDR(t *testing.T) {
	const repos = `"repositories":[{"name":"private-app","path":"/home/dev/private-app"}]`
	insts := []Installation{
		{ID: 1, MachineID: 10, Tool: "opencode", Capabilities: []byte(`{"models":["` + OpenRouterFreeRouter + `"],` + repos + `}`)},
		{ID: 2, MachineID: 10, Tool: "claude-code", Capabilities: []byte(`{` + repos + `}`)},
	}
	accounts := []ToolAccount{{ID: 7, Provider: "openrouter"}, {ID: 8, Provider: "anthropic", ZDR: ZDRMarkYes}}
	offered := func(usable []Installation, p ProjectMarks) []AvailableModel {
		var out []AvailableModel
		for _, m := range ModelsOffered(ModelsFor(usable), usable, accounts, p, true) {
			if m.Tool == "opencode" && m.Account == "openrouter" && m.ID == "free" {
				out = append(out, m)
			}
		}
		return out
	}
	router := offered(insts, ProjectMarks{})
	if len(router) != 1 || router[0].ID != "free" {
		t.Fatalf("without the requirement the router is offered: %+v", router)
	}
	client := ProjectMarks{Name: "Client site", ClientZDR: true}
	var seen bool
	for _, c := range NewDefaultArbiter().ForProject(client, accounts).EvaluateLevelCandidates(ModelsFor(insts), nil, nil, nil, StandardRank, nil, nil) {
		if c.ModelID != "free" {
			continue
		}
		seen = true
		if c.Eligible || c.Reason != "zdr_excluded" {
			t.Fatalf("router candidate = %+v, want ineligible zdr_excluded", c)
		}
	}
	if !seen {
		t.Fatal("the router is not a standard candidate")
	}

	if kept := InstallationsForProject(insts, accounts, client); len(kept) != 1 || kept[0].Tool != "claude-code" {
		t.Fatalf("a client project keeps %+v, want claude-code alone", kept)
	}
	if got := offered(InstallationsForProject(insts, accounts, client), client); len(got) != 0 {
		t.Fatalf("the router is offered on a client project: %+v", got)
	}
	if ref := CheckProjectTool(client, "opencode", insts, accounts); ref == nil || ref.Code != CodeClientZDRRequired {
		t.Fatalf("OpenCode on a client project = %+v, want 409 client_zdr_required", ref)
	}
	for _, p := range []ProjectMarks{{}, {Name: "Site"}} {
		if got := offered(InstallationsForProject(insts, accounts, p), p); len(got) != 1 {
			t.Fatalf("%+v: the router is no longer offered: %+v", p, got)
		}
	}
}
