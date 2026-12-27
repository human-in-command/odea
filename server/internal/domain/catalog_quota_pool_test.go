package domain

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func TestShippedIndependentQuotaPools(t *testing.T) {
	t.Parallel()

	cat := ShippedModelCatalog()
	google, ok := cat.Provider("google")
	if !ok {
		t.Fatal("google provider missing from shipped catalog")
	}
	if want := []string{"gemini", "claude-gpt"}; !slices.Equal(google.IndependentQuotaPools, want) {
		t.Fatalf("google independent_quota_pools = %v, want %v", google.IndependentQuotaPools, want)
	}
	if google.DefaultScope != "gemini" || !slices.Equal(google.ScopeOrder, []string{"", "gemini", "claude-gpt"}) {
		t.Fatalf("google scope_order/default_scope changed: %v / %q", google.ScopeOrder, google.DefaultScope)
	}

	anthropic, ok := cat.Provider("anthropic")
	if !ok {
		t.Fatal("anthropic provider missing from shipped catalog")
	}
	if len(anthropic.IndependentQuotaPools) != 0 {
		t.Fatalf("anthropic independent_quota_pools = %v, want none: opus, sonnet and fable share the account pool", anthropic.IndependentQuotaPools)
	}
	if want := []string{"", "fable", "opus", "sonnet"}; !slices.Equal(anthropic.ScopeOrder, want) {
		t.Fatalf("anthropic scope_order = %v, want %v", anthropic.ScopeOrder, want)
	}
}

func TestResolveModelQuotaPoolAnchors(t *testing.T) {
	t.Parallel()

	cat := ShippedModelCatalog()
	cases := []struct {
		name     string
		provider string
		tool     string
		model    string
		want     ModelQuotaPool
	}{
		{"claude opus is a sublimit of the shared pool", "anthropic", "claude-code", "claude-opus-5-5", ModelQuotaPool{Sublimit: "opus"}},
		{"claude sonnet is a sublimit of the shared pool", "anthropic", "claude-code", "claude-sonnet-4-5", ModelQuotaPool{Sublimit: "sonnet"}},
		{"claude fable is a sublimit of the shared pool", "anthropic", "claude-code", "claude-fable-5-2", ModelQuotaPool{Sublimit: "fable"}},
		{"claude without scope draws on the shared pool", "anthropic", "claude-code", "claude-haiku-5-5", ModelQuotaPool{}},
		{"gemini model is the gemini reserve", "google", "gemini", "gemini-4-neon-high", ModelQuotaPool{QuotaKey: "gemini"}},
		{"claude on google is the claude-gpt reserve", "google", "gemini", "claude-opus-5-5", ModelQuotaPool{QuotaKey: "claude-gpt"}},
		{"unscoped google model falls to the default reserve", "google", "gemini", "unknown-model-x", ModelQuotaPool{QuotaKey: "gemini"}},
		{"blank provider is read from the tool", "", "claude-code", "claude-opus-5-5", ModelQuotaPool{Sublimit: "opus"}},
		{"blank provider and unknown tool give the shared pool", "", "no-such-tool", "claude-opus-5-5", ModelQuotaPool{}},
		{"provider without scopes draws on the shared pool", "openai", "codex", "gpt-6.1-terra", ModelQuotaPool{}},
		{"unknown provider draws on the shared pool without scope", "no-such-provider", "claude-code", "claude-opus-5-5", ModelQuotaPool{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := cat.ResolveModelQuotaPool(tc.provider, tc.tool, tc.model); got != tc.want {
				t.Fatalf("ResolveModelQuotaPool(%q, %q, %q) = %+v, want %+v", tc.provider, tc.tool, tc.model, got, tc.want)
			}
			if got := ResolveModelQuotaPool(tc.provider, tc.tool, tc.model); got != tc.want {
				t.Fatalf("package ResolveModelQuotaPool(%q, %q, %q) = %+v, want %+v", tc.provider, tc.tool, tc.model, got, tc.want)
			}
		})
	}
}

func TestResolveModelQuotaPoolCoversCatalog(t *testing.T) {
	t.Parallel()

	cat := ShippedModelCatalog()
	probes := make([]string, 0, len(cat.modelAliases)+len(cat.Families))
	for alias := range cat.modelAliases {
		probes = append(probes, alias)
	}
	for _, fam := range cat.Families {
		probes = append(probes, fam.Prefix+"-probe")
	}
	slices.Sort(probes)

	anthropicPools := []string{"", "opus", "sonnet", "fable"}
	for _, provKey := range sortedMapKeys(cat.Providers) {
		prov := cat.Providers[provKey]
		for _, id := range probes {
			pool := cat.ResolveModelQuotaPool(provKey, "", id)
			if pool.QuotaKey != "" && pool.Sublimit != "" {
				t.Fatalf("%q/%q: both QuotaKey %q and Sublimit %q set", provKey, id, pool.QuotaKey, pool.Sublimit)
			}
			if pool.QuotaKey != "" && !slices.Contains(prov.IndependentQuotaPools, pool.QuotaKey) {
				t.Fatalf("%q/%q: QuotaKey %q is not an independent pool of the provider %v", provKey, id, pool.QuotaKey, prov.IndependentQuotaPools)
			}
			if slices.Contains(prov.IndependentQuotaPools, pool.Sublimit) {
				t.Fatalf("%q/%q: Sublimit %q is an independent pool, it must be a QuotaKey", provKey, id, pool.Sublimit)
			}
			if len(prov.IndependentQuotaPools) == 0 && pool.QuotaKey != "" {
				t.Fatalf("%q/%q: QuotaKey %q but the provider declares no independent pool", provKey, id, pool.QuotaKey)
			}
			switch provKey {
			case "google":
				if !slices.Contains(prov.IndependentQuotaPools, pool.QuotaKey) || pool.Sublimit != "" {
					t.Fatalf("google/%q: pool %+v, want an independent reserve with no sublimit", id, pool)
				}
			case "anthropic":
				if pool.QuotaKey != "" || !slices.Contains(anthropicPools, pool.Sublimit) {
					t.Fatalf("anthropic/%q: pool %+v, want the shared pool with a sublimit among %v", id, pool, anthropicPools)
				}
			}
		}
	}
}

func TestResolveModelQuotaPoolAliasesShareThePool(t *testing.T) {
	t.Parallel()

	cat := ShippedModelCatalog()
	aliases := 0
	for _, canonical := range sortedMapKeys(cat.Models) {
		spec := cat.Models[canonical]
		for _, alias := range spec.Aliases {
			aliasID := strings.ToLower(strings.TrimSpace(alias))
			if aliasID == "" {
				continue
			}
			aliases++
			for _, provKey := range sortedMapKeys(cat.Providers) {
				if got, want := cat.ResolveModelQuotaPool(provKey, "", aliasID), cat.ResolveModelQuotaPool(provKey, "", canonical); got != want {
					t.Fatalf("alias %q on %q: pool %+v, canonical pool %+v", aliasID, provKey, got, want)
				}
			}
		}
	}
	if aliases == 0 {
		t.Fatal("shipped catalog declares no model alias to check")
	}
}

func TestCatalogIndependentQuotaPoolValidation(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		pools   string
		refused bool
	}{
		{name: "pools listed in scope_order", pools: `"scope_order": ["", "gemini", "claude-gpt"], "independent_quota_pools": ["gemini", "claude-gpt"]`},
		{name: "no pools declared", pools: `"scope_order": ["", "opus"]`},
		{name: "pools without scope_order", pools: `"independent_quota_pools": ["gemini"]`},
		{name: "empty pool name", pools: `"independent_quota_pools": [""]`, refused: true},
		{name: "padded pool name", pools: `"independent_quota_pools": [" gemini"]`, refused: true},
		{name: "duplicate pool name", pools: `"independent_quota_pools": ["gemini", "gemini"]`, refused: true},
		{name: "pool missing from scope_order", pools: `"scope_order": ["", "gemini"], "independent_quota_pools": ["claude-gpt"]`, refused: true},
		{name: "uppercase pool name", pools: `"independent_quota_pools": ["Gemini"]`, refused: true},
		{name: "pool name of 41 characters", pools: `"independent_quota_pools": ["` + strings.Repeat("a", 41) + `"]`, refused: true},
		{name: "pool name of 40 characters", pools: `"independent_quota_pools": ["` + strings.Repeat("a", 40) + `"]`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cat, problems := LoadModelCatalogFromFS(fstest.MapFS{
				"catalog/providers.json": &fstest.MapFile{Data: []byte(`{"schema_version": 1, "providers": {
					"poolprov": {"display_name": "Pool Provider", ` + tc.pools + `}}}`)},
			})
			_, loaded := cat.Providers["poolprov"]
			if refused := len(problems) > 0; refused != tc.refused || loaded == tc.refused {
				t.Fatalf("refused=%v loaded=%v problems=%v", refused, loaded, problems)
			}
		})
	}
}
