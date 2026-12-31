package domain

import (
	"slices"
	"testing"
	"testing/fstest"
	"time"
)

func TestCatalogDrivenProviderAndToolPoliciesWithOverrides(t *testing.T) {
	t.Cleanup(func() { LoadInstanceCatalog(nil) })

	fsys := fstest.MapFS{
		"catalog/providers.json": &fstest.MapFile{Data: []byte(`{
			"schema_version": 1,
			"providers": {
				"acme": {
					"display_name": "Acme AI",
					"caution_factor": 1.75,
					"quota_read_interval_s": 600,
					"primary_quota_window": {
						"window": "week",
						"scope": "core",
						"default_uncertainty_pct": 12
					},
					"max_guard_policy": "fail_closed_max",
					"max_guard_prefixes": ["acme-"],
					"max_guard_vendor_tokens": ["acmevendor"],
					"below_max_families": ["acme-mini", "mini"],
					"offer_policy": {
						"mode": "whitelist",
						"whitelist": ["acme/free-a"]
					}
				}
			}
		}`)},
		"catalog/tools.json": &fstest.MapFile{Data: []byte(`{
			"schema_version": 1,
			"tools": {
				"acmetool": {
					"display_name": "Acme CLI",
					"native_provider": "acme",
					"aliases": ["acme-cli"],
					"multi_provider": true,
					"auto_order": 4,
					"supports_worktree_isolation": true,
					"accepted_efforts": ["low", "high"],
					"reconnect_hosts": ["login.acme.example"]
				}
			}
		}`)},
	}
	if problems := LoadInstanceCatalog(fsys); len(problems) != 0 {
		t.Fatalf("LoadInstanceCatalog problems: %v", problems)
	}

	if got := NormalizeToolAlias("acme-cli"); got != "acmetool" {
		t.Errorf("NormalizeToolAlias(acme-cli) = %q, want acmetool", got)
	}
	if got := ProviderOfTool("acme-cli"); got != "acme" {
		t.Errorf("ProviderOfTool(acme-cli) = %q, want acme", got)
	}
	if got := ToolDisplayName("acme-cli"); got != "Acme CLI" {
		t.Errorf("ToolDisplayName(acme-cli) = %q, want Acme CLI", got)
	}
	if !ToolSupportsIsolation("acme-cli") {
		t.Error("ToolSupportsIsolation(acme-cli) = false, want true")
	}
	if !ToolAcceptsReasoning("acme-cli", "high") || ToolAcceptsReasoning("acme-cli", "medium") {
		t.Error("ToolAcceptsReasoning mismatch for acme-cli")
	}
	if !IsReconnectableTool("acmetool") || !AllowedReconnectURL("acmetool", "https://sub.login.acme.example/oauth") || AllowedReconnectURL("acmetool", "https://evil.example/oauth") {
		t.Error("reconnect host policy mismatch for instance-added tool")
	}
	if got := CautionFactor("acme"); got != 1.75 {
		t.Errorf("CautionFactor(acme) = %v, want 1.75", got)
	}
	win, scope, unc, ok := PrimaryQuotaWindowForProvider("acme")
	if !ok || win != "week" || scope != "core" || unc != 12 {
		t.Errorf("PrimaryQuotaWindowForProvider(acme) = (%q, %q, %d, %v)", win, scope, unc, ok)
	}
	if !OfferModelAllowed("acme", "acme/free-a", AllowancePayerFree, AccessModeAPIKey) || OfferModelAllowed("acme", "acme/paid-b", AllowancePayerFree, AccessModeAPIKey) {
		t.Error("OfferModelAllowed mismatch for instance-added provider whitelist")
	}
	if spec, ok := ActiveModelCatalog().Tool("acme-cli"); !ok || !spec.MultiProvider {
		t.Errorf("Tool(acme-cli) = (%+v, %v), want MultiProvider=true", spec, ok)
	}
	if order := ActiveModelCatalog().DefaultToolOrder(); !slices.Equal(order, []string{"pi", "opencode", "dsh", "acmetool"}) {
		t.Errorf("DefaultToolOrder() = %v", order)
	}

	// Custom provider fail-closed max guard policy.
	if got := GuardModelRank("acmetool", "acme-ultra-1", "", MaxRank, nil, nil); got != MaxRank {
		t.Errorf("GuardModelRank(acme-ultra-1) = %d, want %d", got, MaxRank)
	}
	if got := GuardModelRank("acmetool", "acmevendor.mini-1", "", MaxRank, nil, nil); got != 0 {
		t.Errorf("GuardModelRank(acmevendor.mini-1) = %d, want 0", got)
	}
	if got := GuardModelRank("acmetool", "acme-mini-2", "", MaxRank, nil, nil); got != 0 {
		t.Errorf("GuardModelRank(acme-mini-2) = %d, want 0", got)
	}
	if got := GuardModelRank("acmetool", "unrelated-model", "", MaxRank, nil, nil); got != 0 {
		t.Errorf("GuardModelRank(unrelated-model) = %d, want 0", got)
	}

	// UnknownFillings picks up instance-added provider from catalog tools.
	unknown := UnknownFillings([]ToolAccount{{ID: 1, Provider: "anthropic", Type: "subscription", Capabilities: []byte(`{"present":{"odea/account.quota.read":{}}}`)}, {ID: 2, Provider: "acme", Type: "subscription"}}, nil, time.Now())
	if !unknown["acme"] {
		t.Errorf("expected instance-added acme provider in UnknownFillings, got %+v", unknown)
	}
}

func TestCanonicalModelIDStripsAllCatalogPrefixes(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"xai.grok-4.7":                 "grok-4.7",
		"eu.mistral.mistral-large-4":   "mistral-large-4",
		"cursor.composer-2":            "composer-2",
		"us.anthropic.claude-opus-5-5": "claude-opus-5-5",
	}
	for in, want := range cases {
		if got := CanonicalModelID(in); got != want {
			t.Errorf("CanonicalModelID(%q) = %q, want %q", in, got, want)
		}
	}
}
