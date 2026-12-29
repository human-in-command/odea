package domain

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"odea/server/models"
)

func TestCatalogClosedLists(t *testing.T) {
	t.Parallel()

	for _, r := range AllCatalogReliabilities() {
		if !r.Valid() {
			t.Errorf("CatalogReliability(%q).Valid() = false", r)
		}
	}
	if CatalogReliability("guessed").Valid() {
		t.Error("CatalogReliability(guessed).Valid() = true")
	}

	for _, ttl := range AllCacheWriteTTLs() {
		if !ttl.Valid() {
			t.Errorf("CacheWriteTTL(%q).Valid() = false", ttl)
		}
	}
	if CacheWriteTTL("2h").Valid() {
		t.Error("CacheWriteTTL(2h).Valid() = true")
	}

	for _, mode := range AllOfferPolicyModes() {
		if !mode.Valid() {
			t.Errorf("OfferPolicyMode(%q).Valid() = false", mode)
		}
	}
	if OfferPolicyMode("custom").Valid() {
		t.Error("OfferPolicyMode(custom).Valid() = true")
	}

	for _, nat := range AllMetricNatures() {
		if !nat.Valid() {
			t.Errorf("MetricNature(%q).Valid() = false", nat)
		}
	}
	if MetricNature("avg").Valid() {
		t.Error("MetricNature(avg).Valid() = true")
	}

	for _, gp := range AllMaxGuardPolicies() {
		if !gp.Valid() {
			t.Errorf("MaxGuardPolicy(%q).Valid() = false", gp)
		}
	}
	if MaxGuardPolicy("block").Valid() {
		t.Error("MaxGuardPolicy(block).Valid() = true")
	}
}

func TestShippedCatalogValid(t *testing.T) {
	t.Parallel()

	cat := ShippedModelCatalog()
	if cat == nil || cat.Version == "" {
		t.Fatalf("expected non-empty shipped catalog version, got %+v", cat)
	}
	if cat.PricingUpdated == "" {
		t.Fatal("expected non-empty pricing_updated")
	}

	bundle, err := readShippedBundle(models.FS)
	if err != nil {
		t.Fatalf("readShippedBundle: %v", err)
	}
	reloaded, err := loadModelCatalogFromBundles(bundle, catalogOverrides{})
	if err != nil {
		t.Fatalf("reload shipped catalog: %v", err)
	}
	if reloaded.Version != cat.Version {
		t.Fatalf("catalog version not deterministic: %q vs %q", reloaded.Version, cat.Version)
	}

	// Verify active catalog defaults to shipped and every shipped model resolves.
	if ActiveModelCatalog().Version != cat.Version {
		t.Fatalf("ActiveModelCatalog().Version = %q, want %q", ActiveModelCatalog().Version, cat.Version)
	}
	for id, spec := range cat.Models {
		canon, got, ok := cat.Model(strings.ToUpper(id))
		if !ok || canon != id || got.Provider != spec.Provider {
			t.Fatalf("Model(%q) lookup failed: ok=%v canon=%q", id, ok, canon)
		}
		if spec.ContextWindow != nil && (spec.ContextWindow.Tokens < 1 || spec.ContextWindow.Tokens > MaxCatalogModelWindow) {
			t.Fatalf("model %q invalid window %d", id, spec.ContextWindow.Tokens)
		}
	}
	for _, wantOrder := range []string{"pi", "opencode", "dsh"} {
		if !slices.Contains(cat.DefaultToolOrder(), wantOrder) {
			t.Fatalf("DefaultToolOrder() = %v missing %q", cat.DefaultToolOrder(), wantOrder)
		}
	}
	wantDefaultOrder := []string{"pi", "opencode", "dsh"}
	if !slices.Equal(cat.DefaultToolOrder(), wantDefaultOrder) {
		t.Fatalf("DefaultToolOrder() = %v, want %v", cat.DefaultToolOrder(), wantDefaultOrder)
	}
}

func TestCatalogInstanceOverrideMerge(t *testing.T) {
	t.Cleanup(func() {
		LoadInstanceCatalog(fstest.MapFS{})
		modelGrid = gridOf(shippedFiles, nil)
	})

	shippedVer := ShippedModelCatalog().Version

	t.Run("directory without catalog subdir keeps shipped cleanly", func(t *testing.T) {
		if problems := LoadInstanceCatalog(fstest.MapFS{
			"README.md": &fstest.MapFile{Data: []byte("no catalog here")},
		}); len(problems) != 0 {
			t.Fatalf("unexpected problems: %v", problems)
		}
		if ActiveModelCatalog().Version != shippedVer {
			t.Fatalf("expected shipped version %q, got %q", shippedVer, ActiveModelCatalog().Version)
		}
	})

	t.Run("add new model, override existing model, prepend family, add provider+tool+grid", func(t *testing.T) {
		fsys := fstest.MapFS{
			"catalog/providers.json": &fstest.MapFile{Data: []byte(`{
				"schema_version": 1,
				"providers": {
					"customprov": {
						"display_name": "Custom Provider",
						"caution_factor": 1.1,
						"offer_policy": { "mode": "any" }
					}
				}
			}`)},
			"catalog/tools.json": &fstest.MapFile{Data: []byte(`{
				"schema_version": 1,
				"tools": {
					"customtool": {
						"display_name": "Custom Tool",
						"native_provider": "customprov",
						"default_metric_nature": "fill"
					}
				}
			}`)},
			"catalog/families.json": &fstest.MapFile{Data: []byte(`{
				"schema_version": 1,
				"families": [
					{
						"id": "claude-opus-6",
						"prefix": "claude-opus-6",
						"provider": "anthropic",
						"quota_scopes": { "anthropic": "opus" },
						"context_window": { "tokens": 2000000, "reliability": "official", "source": "Override" }
					}
				]
			}`)},
			"catalog/models.json": &fstest.MapFile{Data: []byte(`{
				"schema_version": 1,
				"models": {
					"claude-opus-6-0": {
						"provider": "anthropic",
						"family": "claude-opus-6",
						"display_name": "Opus 6.0",
						"quota_scopes": { "anthropic": "opus" },
						"context_window": { "tokens": 2000000, "reliability": "official", "source": "Override" },
						"pricing": {
							"input_per_m": 6.0,
							"output_per_m": 30.0,
							"cache_write_5m_ratio": 1.25,
							"cache_write_1h_ratio": 2.0,
							"cache_read_ratio": 0.05,
							"default_cache_write_ttl": "1h"
						}
					},
					"claude-opus-5-5": {
						"provider": "anthropic",
						"display_name": "Opus 5.5 Overridden",
						"context_window": { "tokens": 1500000, "reliability": "observed", "source": "Override" }
					},
					"claude-opus-4": {
						"disabled": true
					}
				}
			}`)},
			"customtool__customprov.json": &fstest.MapFile{Data: []byte(`{
				"provider": "customprov",
				"models": [{"model": "custom-model-1", "level": "standard"}]
			}`)},
		}

		problems := LoadInstanceCatalog(fsys)
		if len(problems) != 0 {
			t.Fatalf("LoadInstanceCatalog problems: %v", problems)
		}
		cat := ActiveModelCatalog()
		if cat.Version == shippedVer {
			t.Fatal("expected effective version to change after overrides")
		}
		if _, m, ok := cat.Model("claude-opus-6-0"); !ok || m.ContextWindow == nil || m.ContextWindow.Tokens != 2_000_000 {
			t.Fatalf("new model claude-opus-6-0 = %+v (ok=%v)", m, ok)
		}
		if _, m, ok := cat.Model("claude-opus-5-5"); !ok || m.ContextWindow.Tokens != 1_500_000 {
			t.Fatalf("overridden claude-opus-5-5 = %+v (ok=%v)", m, ok)
		}
		if _, _, ok := cat.Model("claude-sonnet-5-5"); !ok {
			t.Fatal("sibling model claude-sonnet-5-5 disappeared after override")
		}
		if _, _, ok := cat.Model("claude-opus-4"); ok {
			t.Fatal("disabled model claude-opus-4 must be removed")
		}
		if fam, ok := cat.MatchFamily("claude-opus-6-1"); !ok || fam.ID != "claude-opus-6" || fam.ContextWindow.Tokens != 2_000_000 {
			t.Fatalf("prepended family MatchFamily(claude-opus-6-1) = %+v (ok=%v)", fam, ok)
		}
		if cat.ProviderDisplayName("customprov") != "Custom Provider" || cat.ToolDisplayName("customtool") != "Custom Tool" {
			t.Fatalf("custom provider/tool display mismatch: %q / %q", cat.ProviderDisplayName("customprov"), cat.ToolDisplayName("customtool"))
		}

		tools, gridProblems := LoadInstanceModels(fsys)
		if len(gridProblems) != 0 || !slices.Contains(tools, "customtool") {
			t.Fatalf("LoadInstanceModels with custom provider+tool: tools=%v problems=%v", tools, gridProblems)
		}
	})

	t.Run("invalid override files are ignored without losing valid siblings or shipped", func(t *testing.T) {
		fsys := fstest.MapFS{
			"catalog/providers.json": &fstest.MapFile{Data: []byte(`{"schema_version": 1, "unknown_field": true, "providers": {}}`)},
			"catalog/models.json": &fstest.MapFile{Data: []byte(`{
				"schema_version": 1,
				"models": {
					"claude-opus-7-0": {
						"provider": "anthropic",
						"display_name": "Opus 7.0",
						"context_window": { "tokens": 1000000, "reliability": "official" }
					}
				}
			}`)},
		}
		problems := LoadInstanceCatalog(fsys)
		if len(problems) != 1 {
			t.Fatalf("expected 1 problem for unknown_field, got %v", problems)
		}
		if _, _, ok := ActiveModelCatalog().Model("claude-opus-7-0"); !ok {
			t.Fatal("valid models.json override should still apply when providers.json is invalid")
		}

		// Dangling provider reference in models.json is rejected while keeping shipped intact.
		badRefFS := fstest.MapFS{
			"catalog/models.json": &fstest.MapFile{Data: []byte(`{
				"schema_version": 1,
				"models": {
					"bad-model": { "provider": "missing-provider" }
				}
			}`)},
		}
		problems = LoadInstanceCatalog(badRefFS)
		if len(problems) != 1 {
			t.Fatalf("expected 1 problem for dangling provider, got %v", problems)
		}
		if ActiveModelCatalog().Version != shippedVer {
			t.Fatalf("catalog version = %q, want shipped %q after rejected override", ActiveModelCatalog().Version, shippedVer)
		}
	})

	t.Run("missing root dir reports error cleanly", func(t *testing.T) {
		cat, problems := LoadModelCatalogFromFS(nil)
		if len(problems) != 0 || cat.Version != shippedVer {
			t.Fatalf("nil fsys = (%v, %v)", cat.Version, problems)
		}
	})
}

func TestCatalogZeroOverrideParity(t *testing.T) {
	t.Parallel()

	cat := ShippedModelCatalog()

	wantAliases := map[string]string{
		"claude":       "claude-code",
		"claude_code":  "claude-code",
		"claudecode":   "claude-code",
		"gemini-cli":   "gemini",
		"gemini_cli":   "gemini",
		"cursor":       "cursor-agent",
		"cursor_agent": "cursor-agent",
		"codex-cli":    "codex",
		"codex_cli":    "codex",
		"open-code":    "opencode",
		"open_code":    "opencode",
	}
	for alias, want := range wantAliases {
		if got := cat.NormalizeToolAlias(alias); got != want {
			t.Errorf("NormalizeToolAlias(%q) = %q, want %q", alias, got, want)
		}
	}
	wantProviders := map[string]string{
		"claude-code":  "anthropic",
		"gemini":       "google",
		"zcode":        "zai",
		"cursor-agent": "cursor",
		"cursor-ide":   "cursor",
		"opencode":     "opencode",
		"pi":           "openrouter",
		"dsh":          "openrouter",
		"vibe":         "mistral",
		"grok":         "xai",
		"codex":        "openai",
	}
	for tool, want := range wantProviders {
		if got := cat.ProviderOfTool(tool); got != want {
			t.Errorf("ProviderOfTool(%q) = %q, want %q", tool, got, want)
		}
	}
	for _, tool := range []string{"claude-code", "claude", "codex", "cursor-agent", "cursor-ide", "gemini", "grok", "zcode", "unknown-tool", ""} {
		if got, want := cat.ToolDisplayName(tool), ToolDisplayName(tool); got != want {
			t.Errorf("ToolDisplayName(%q) = %q, want %q", tool, got, want)
		}
		if got, want := cat.ToolSupportsIsolation(tool), ToolSupportsIsolation(tool); got != want {
			t.Errorf("ToolSupportsIsolation(%q) = %v, want %v", tool, got, want)
		}
		for _, eff := range []string{"", "low", "medium", "high", "xhigh", "max", "custom", "bad effort"} {
			if got, want := cat.ToolAcceptsReasoning(tool, eff), ToolAcceptsReasoning(tool, eff); got != want {
				t.Errorf("ToolAcceptsReasoning(%q, %q) = %v, want %v", tool, eff, got, want)
			}
		}
	}
	wantHostsByTool := map[string][]string{
		"claude-code":  {"claude.com", "claude.ai", "anthropic.com"},
		"cursor-agent": {"cursor.com"},
		"grok":         {"auth.x.ai", "x.ai", "grok.com"},
		"zcode":        {"z.ai"},
	}
	for tool, wantHosts := range wantHostsByTool {
		if got := cat.AllowedReconnectHosts(tool); !slices.Equal(got, wantHosts) {
			t.Errorf("AllowedReconnectHosts(%q) = %v, want %v", tool, got, wantHosts)
		}
	}
	for _, prov := range []string{"anthropic", "google", "openai", "zai", "cursor", "openrouter", "kilo", "requesty", "opencode", "local", "xai", "mistral"} {
		if got, want := cat.CautionFactor(prov), CautionFactor(prov); got != want {
			t.Errorf("CautionFactor(%q) = %v, want %v", prov, got, want)
		}
		if !cat.KnownProvider(prov) {
			t.Errorf("KnownProvider(%q) = false, want true", prov)
		}
		wantWin, wantScope, wantUnc, wantOK := PrimaryQuotaWindowForProvider(prov)
		gotQW, gotOK := cat.PrimaryQuotaWindow(prov)
		if gotOK != wantOK || (wantOK && (gotQW.Window != wantWin || gotQW.Scope != wantScope || gotQW.DefaultUncertaintyPct != wantUnc)) {
			t.Errorf("PrimaryQuotaWindow(%q) = (%+v, %v), want (%q, %q, %d, %v)", prov, gotQW, gotOK, wantWin, wantScope, wantUnc, wantOK)
		}
	}
	if got := cat.ProviderDisplayName("zai"); got != "Z.AI" {
		t.Errorf("ProviderDisplayName(zai) = %q, want Z.AI", got)
	}
	if got := cat.ProviderDisplayName("anthropic"); got != "Claude" {
		t.Errorf("ProviderDisplayName(anthropic) = %q, want Claude", got)
	}

	offerCases := []struct {
		provider, model string
	}{
		{"openrouter", "qwen/qwen3:free"},
		{"openrouter", OpenRouterFreeRouter},
		{"openrouter", "openai/gpt-5"},
		{"kilo", "kilo/model:free"},
		{"kilo", KiloFreeRouter},
		{"kilo", "kilo/paid"},
		{"kilo", "other/model:free"},
		{"requesty", "requesty/google/gemma-4-31b-it"},
		{"requesty", "requesty/other/model"},
		{"opencode", "opencode/muse-ember-1.1-free"},
		{"opencode", "muse-ember-1.1-free"},
		{"local", "ep0/qwen4-35b-a3b"},
		{"local", "qwen4-35b-a3b"},
		{"local", "ep0/"},
		{"anthropic", "claude-opus-5-5"},
	}
	for _, tc := range offerCases {
		if got, want := cat.OfferModelAllowed(tc.provider, tc.model), OfferModelAllowed(tc.provider, tc.model); got != want {
			t.Errorf("OfferModelAllowed(%q, %q) = %v, want %v", tc.provider, tc.model, got, want)
		}
	}

	scopeCases := []struct {
		tool, model, provider string
	}{
		{"claude-code", "claude-fable-5-2", "anthropic"},
		{"claude-code", "claude-opus-5-5", "anthropic"},
		{"claude-code", "claude-sonnet-4-5", "anthropic"},
		{"claude-code", "claude-haiku-5-5", "anthropic"},
		{"gemini", "claude-opus-5-5", "google"},
		{"gemini", "gpt-oss-120b", "google"},
		{"gemini", "gemini-4-neon-high", "google"},
		{"codex", "gpt-6.1-terra", "openai"},
	}
	for _, tc := range scopeCases {
		if got, want := cat.ScopesForModel(tc.tool, tc.model, tc.provider), ScopesForModel(tc.tool, tc.model, tc.provider); !slices.Equal(got, want) {
			t.Errorf("ScopesForModel(%q, %q, %q) = %v, want %v", tc.tool, tc.model, tc.provider, got, want)
		}
	}

	for _, id := range []string{"anthropic.claude-fable-5-2", "us.anthropic.claude-fable-5-2-v1:0", "account:zai-plan/GLM-5.3", "Claude-Opus-5-5"} {
		if got, want := cat.CanonicalModelID(id), CanonicalModelID(id); got != want {
			t.Errorf("CanonicalModelID(%q) = %q, want %q", id, got, want)
		}
	}
}

func TestCatalogQuotaReadIntervalAndToolMetadata(t *testing.T) {
	t.Parallel()

	cat := ShippedModelCatalog()
	high5h := 75.0
	low5h := 25.0

	if got := cat.QuotaReadInterval("anthropic", &high5h); got != 30*time.Minute {
		t.Errorf("anthropic high5h = %v, want 30m", got)
	}
	if got := cat.QuotaReadInterval("zai", &low5h); got != 15*time.Minute {
		t.Errorf("zai low5h = %v, want 15m", got)
	}
	if got := cat.QuotaReadInterval("zai", &high5h); got != 5*time.Minute {
		t.Errorf("zai high5h = %v, want 5m", got)
	}
	if got := cat.QuotaReadInterval("openrouter", nil); got != 5*time.Minute {
		t.Errorf("openrouter nil = %v, want 5m", got)
	}
	if got := cat.QuotaReadInterval("OpenRouter", &low5h); got != 5*time.Minute {
		t.Errorf("OpenRouter low5h = %v, want 5m", got)
	}
	if got := cat.QuotaReadInterval("unknown-provider", &low5h); got != 15*time.Minute {
		t.Errorf("unknown provider low5h = %v, want 15m", got)
	}
	if got := cat.QuotaReadInterval("unknown-provider", &high5h); got != 5*time.Minute {
		t.Errorf("unknown provider high5h = %v, want 5m", got)
	}

	engineCases := map[string]string{
		"":            "?",
		"claude-code": "claude",
		"claude":      "claude",
		"gemini":      "gemini",
		"codex":       "gpt",
		"zcode":       "glm",
		"cursor":      "cursor",
		"opencode":    "openrouter",
		"pi":          "openrouter",
		"dsh":         "openrouter",
		"vibe":        "mistral",
		"grok":        "xai",
		"custom-tool": "custom-tool",
	}
	for tool, want := range engineCases {
		if got := cat.ToolEngine(tool); got != want {
			t.Errorf("ToolEngine(%q) = %q, want %q", tool, got, want)
		}
	}

	familyCases := map[string]string{
		"":            "",
		"claude-code": "claude",
		"claude":      "claude",
		"codex":       "codex",
		"cursor":      "cursor",
		"cursor-ide":  "cursor",
		"gemini":      "gemini",
		"zcode":       "zcode",
		"opencode":    "opencode",
	}
	for tool, want := range familyCases {
		if got := cat.ToolFamily(tool); got != want {
			t.Errorf("ToolFamily(%q) = %q, want %q", tool, got, want)
		}
	}

	if got := NormalizeMetricNature("", "cursor-agent"); got != MetricNatureCumulative {
		t.Errorf("NormalizeMetricNature('', cursor-agent) = %q, want cumulative", got)
	}
	if got := NormalizeMetricNature("", "codex"); got != MetricNatureFill {
		t.Errorf("NormalizeMetricNature('', codex) = %q, want fill", got)
	}
	if got := NormalizeMetricNature("", "claude-code"); got != MetricNatureFill {
		t.Errorf("NormalizeMetricNature('', claude-code) = %q, want fill", got)
	}
	if got := NormalizeMetricNature(" Fill ", "cursor-agent"); got != MetricNatureFill {
		t.Errorf("NormalizeMetricNature( Fill , cursor-agent) = %q, want fill", got)
	}
	if got := NormalizeMetricNature(" cumulative ", "codex"); got != MetricNatureCumulative {
		t.Errorf("NormalizeMetricNature( cumulative , codex) = %q, want cumulative", got)
	}

	fsys := fstest.MapFS{
		"catalog/providers.json": &fstest.MapFile{Data: []byte(`{
			"schema_version": 1,
			"providers": {
				"fixedprov": {
					"display_name": "Fixed Prov",
					"quota_read_interval_s": 1200
				},
				"accelprov": {
					"display_name": "Accel Prov",
					"quota_read_interval_s": 600,
					"quota_read_fast_interval_s": 120
				}
			}
		}`)},
		"catalog/tools.json": &fstest.MapFile{Data: []byte(`{
			"schema_version": 1,
			"tools": {
				"customcli": {
					"display_name": "Custom CLI",
					"family": "customfam",
					"engine": "customeng",
					"native_provider": "fixedprov",
					"aliases": ["ccli"],
					"default_metric_nature": "cumulative"
				}
			}
		}`)},
	}
	customCat, problems := LoadModelCatalogFromFS(fsys)
	if len(problems) != 0 {
		t.Fatalf("LoadModelCatalogFromFS problems: %v", problems)
	}
	if got := customCat.QuotaReadInterval("fixedprov", &high5h); got != 20*time.Minute {
		t.Errorf("fixedprov without fast interval = %v, want 20m", got)
	}
	if got := customCat.QuotaReadInterval("accelprov", &low5h); got != 10*time.Minute {
		t.Errorf("accelprov low5h = %v, want 10m", got)
	}
	if got := customCat.QuotaReadInterval("accelprov", &high5h); got != 2*time.Minute {
		t.Errorf("accelprov high5h = %v, want 2m", got)
	}
	if got := customCat.ToolEngine("ccli"); got != "customeng" {
		t.Errorf("custom ToolEngine(ccli) = %q, want customeng", got)
	}
	if got := customCat.ToolFamily("ccli"); got != "customfam" {
		t.Errorf("custom ToolFamily(ccli) = %q, want customfam", got)
	}
	if got := customCat.ToolMetricNature("ccli"); got != MetricNatureCumulative {
		t.Errorf("custom ToolMetricNature(ccli) = %q, want cumulative", got)
	}
	if got := customCat.ToolAgentSlug("customcli"); got != "customcli" {
		t.Errorf("ToolAgentSlug(customcli) with absent agent_slug = %q, want customcli", got)
	}
}

func TestCatalogToolAgentSlugValidationAndLookup(t *testing.T) {
	t.Parallel()

	shipped := ShippedModelCatalog()
	if got := shipped.ToolAgentSlug("claude-code"); got != "claude" {
		t.Errorf("ToolAgentSlug(claude-code) = %q, want claude", got)
	}
	if got := shipped.ToolAgentSlug("cursor-agent"); got != "cursor-agent" {
		t.Errorf("ToolAgentSlug(cursor-agent) = %q, want cursor-agent", got)
	}

	invalidSlugs := []struct {
		name string
		slug string
	}{
		{name: "empty", slug: ""},
		{name: "whitespace", slug: "   "},
		{name: "uppercase", slug: "Claude"},
		{name: "underscore", slug: "claude_code"},
		{name: "space", slug: "claude code"},
		{name: "slash", slug: "claude/code"},
	}
	for _, tc := range invalidSlugs {
		t.Run("reject_"+tc.name, func(t *testing.T) {
			t.Parallel()
			fsys := fstest.MapFS{
				"catalog/tools.json": &fstest.MapFile{Data: []byte(`{
					"schema_version": 1,
					"tools": {
						"badtool": {
							"display_name": "Bad Tool",
							"agent_slug": "` + tc.slug + `"
						}
					}
				}`)},
			}
			cat, problems := LoadModelCatalogFromFS(fsys)
			if len(problems) != 1 {
				t.Fatalf("expected 1 validation problem for agent_slug=%q, got %v", tc.slug, problems)
			}
			if _, ok := cat.Tools["badtool"]; ok {
				t.Fatalf("invalid catalog/tools.json must be rejected without loading badtool")
			}
		})
	}
}

func TestCatalogPromptCacheValidation(t *testing.T) {
	t.Parallel()

	const src = `"source": "https://example.com/cache"`
	cases := []struct {
		name    string
		cache   string
		refused bool
	}{
		{name: "client with choices", cache: `{"set_by": "client", "choices": ["5m", "1h"], ` + src + `}`},
		{name: "provider without figures", cache: `{"set_by": "provider"}`},
		{name: "lifetime of unknown setter", cache: `{"lifetime_minutes": 10, ` + src + `}`},
		{name: "provider with choices", cache: `{"set_by": "provider", "choices": ["5m"], ` + src + `}`, refused: true},
		{name: "choices without setter", cache: `{"choices": ["5m"], ` + src + `}`, refused: true},
		{name: "unknown setter", cache: `{"set_by": "tool"}`, refused: true},
		{name: "choice off the list", cache: `{"set_by": "client", "choices": ["none"], ` + src + `}`, refused: true},
		{name: "negative lifetime", cache: `{"lifetime_minutes": -1, ` + src + `}`, refused: true},
		{name: "figure without source", cache: `{"lifetime_minutes": 10}`, refused: true},
		{name: "source not https", cache: `{"source": "http://example.com"}`, refused: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cat, problems := LoadModelCatalogFromFS(fstest.MapFS{
				"catalog/tools.json": &fstest.MapFile{Data: []byte(`{"schema_version": 1, "tools": {
					"cachetool": {"display_name": "Cache Tool", "prompt_cache": ` + tc.cache + `}}}`)},
			})
			_, loaded := cat.Tools["cachetool"]
			if refused := len(problems) > 0; refused != tc.refused || loaded == tc.refused {
				t.Fatalf("refused=%v loaded=%v problems=%v", refused, loaded, problems)
			}
		})
	}
}

func TestShippedPromptCacheStaysUnknownWithoutData(t *testing.T) {
	t.Parallel()

	cat := ShippedModelCatalog()
	claude, _ := cat.Tool("claude-code")
	if claude.PromptCache == nil || claude.PromptCache.SetBy != PromptCacheSetByClient ||
		claude.PromptCache.LifetimeMinutes != 60 {
		t.Fatalf("claude-code prompt_cache = %+v", claude.PromptCache)
	}
	other, ok := cat.Tool("opencode")
	if !ok || other.PromptCache != nil {
		t.Fatalf("opencode prompt_cache = %+v, want unknown", other.PromptCache)
	}
}
