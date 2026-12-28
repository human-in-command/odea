package httpx

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestBuildCatalogResponseNilAndEmpty(t *testing.T) {
	t.Parallel()

	got := BuildCatalogResponse(nil)
	if got.Version != "" {
		t.Fatalf("Version = %q, want empty", got.Version)
	}
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("marshal nil catalog projection: %v", err)
	}
	if strings.Contains(string(raw), ":null") {
		t.Fatalf("expected non-null empty collections, got %s", raw)
	}
}

func TestBuildCatalogResponseOmitsInternalAndPricingFields(t *testing.T) {
	t.Parallel()

	cat := &domain.ModelCatalog{
		Version:           "abc123",
		PricingUpdated:    "2026-12-20",
		CanonicalPrefixes: []string{"m-"},
		WindowSuffixes: map[string]domain.ContextWindowSpec{
			"[1m]": {Tokens: 1_000_000, Reliability: domain.CatalogReliabilityOfficial, Source: "suffix"},
		},
		Providers: map[string]domain.ProviderSpec{
			"prov": {
				DisplayName:            "Prov",
				CautionFactor:          1.5,
				QuotaReadIntervalS:     900,
				QuotaReadFastIntervalS: 300,
				PrimaryQuotaWindow:     &domain.CatalogQuotaWindow{Window: "week", DefaultUncertaintyPct: 20},
				ScopeOrder:             []string{"", "fast"},
				DefaultScope:           "fast",
				MaxGuardPolicy:         domain.MaxGuardFailClosed,
				MaxGuardPrefixes:       []string{"m-"},
				MaxGuardVendorTokens:   []string{"prov"},
				BelowMaxFamilies:       []string{"m-small"},
				OfferPolicy: &domain.CatalogOfferPolicy{
					Mode:       domain.OfferPolicyWhitelist,
					Whitelist:  []string{"prov/a"},
					FreeSuffix: ":free",
				},
			},
		},
		Tools: map[string]domain.ToolSpec{
			"tool-a": {
				DisplayName:          "Tool A",
				Family:               "fam",
				Icon:                 "icon-a",
				Engine:               "eng-a",
				NativeProvider:       "prov",
				Aliases:              []string{"ta"},
				MultiProvider:        true,
				AutoOrder:            2,
				Connectable:          true,
				AutoRead:             true,
				DefaultMetricNature:  domain.MetricNatureFill,
				DefaultCacheWriteTTL: domain.CacheWriteTTL1h,
				PromptCache: &domain.PromptCacheSpec{
					SetBy:           domain.PromptCacheSetByClient,
					Choices:         []domain.CacheWriteTTL{domain.CacheWriteTTL5m},
					LifetimeMinutes: 5,
					Source:          "https://example.com/cache",
				},
				SupportsWorktreeIsolation: true,
				AcceptedEfforts:           []string{"low", "high"},
				ReconnectHosts:            []string{"secret.internal.example"},
				FallbackModels:            []string{"m-1"},
				DefaultModel:              "m-1",
			},
		},
		Families: []domain.ModelFamilySpec{
			{
				ID:            "fam-1",
				Prefix:        "m-",
				Provider:      "prov",
				QuotaScopes:   map[string]string{"prov": "fast"},
				ContextWindow: &domain.ContextWindowSpec{Tokens: 200_000, Reliability: domain.CatalogReliabilityObserved},
				DefaultPricing: &domain.ModelPricingSpec{
					InputPerM: 5.0, OutputPerM: 25.0, CacheWrite5mRatio: 1.25, CacheWrite1hRatio: 2.0, CacheReadRatio: 0.1,
				},
			},
		},
		Models: map[string]domain.ModelSpec{
			"m-1": {
				Provider:       "prov",
				Family:         "fam-1",
				DisplayName:    "Model 1",
				Aliases:        []string{"m1"},
				QuotaScopes:    map[string]string{"prov": "fast"},
				RetiredInTools: []string{"old-tool"},
				ContextWindow:  &domain.ContextWindowSpec{Tokens: 200_000, Reliability: domain.CatalogReliabilityOfficial},
				Pricing: &domain.ModelPricingSpec{
					InputPerM: 3.0, OutputPerM: 15.0, CacheWrite5mRatio: 1.25, CacheWrite1hRatio: 2.0, CacheReadRatio: 0.1,
				},
			},
		},
	}

	got := BuildCatalogResponse(cat)
	if got.Version != "abc123" ||
		len(got.CanonicalPrefixes) != 1 ||
		got.CanonicalPrefixes[0] != "m-" ||
		got.WindowSuffixes["[1m]"].Tokens != 1_000_000 ||
		got.Providers["prov"].OfferPolicy.Mode != apiv3.OfferPolicyWhitelist ||
		got.Tools["tool-a"].DefaultMetricNature != apiv3.MetricNatureFill ||
		len(got.Families) != 1 ||
		got.Models["m-1"].DisplayName != "Model 1" {
		t.Fatalf("unexpected projection: %+v", got)
	}

	wantCache := &apiv3.CatalogPromptCache{
		SetBy:           apiv3.PromptCacheSetByClient,
		Choices:         []apiv3.PromptCacheChoice{apiv3.PromptCacheChoice5m},
		LifetimeMinutes: 5,
		Source:          "https://example.com/cache",
	}
	if !reflect.DeepEqual(got.Tools["tool-a"].PromptCache, wantCache) {
		t.Fatalf("prompt cache projection: %+v", got.Tools["tool-a"].PromptCache)
	}

	rawBytes, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("marshal projection: %v", err)
	}
	raw := string(rawBytes)
	for _, forbidden := range []string{
		"pricing_updated", "caution_factor",
		"quota_read_interval_s", "quota_read_fast_interval_s", "primary_quota_window",
		"max_guard_policy", "max_guard_prefixes", "max_guard_vendor_tokens", "below_max_families",
		"default_cache_write_ttl", "reconnect_hosts", "default_pricing", "pricing",
		"input_per_m", "output_per_m", "secret.internal.example",
	} {
		if strings.Contains(raw, forbidden) {
			t.Fatalf("projected JSON leaked forbidden field/value %q: %s", forbidden, raw)
		}
	}
}

func TestBuildCatalogResponseShippedCatalog(t *testing.T) {
	t.Parallel()

	cat := domain.ShippedModelCatalog()
	got := BuildCatalogResponse(cat)
	if got.Version == "" || got.Version != cat.Version {
		t.Fatalf("Version = %q, want %q", got.Version, cat.Version)
	}
	if len(got.WindowSuffixes) == 0 || len(got.Providers) == 0 || len(got.Tools) == 0 || len(got.Families) == 0 || len(got.Models) == 0 {
		t.Fatalf("expected non-empty shipped catalog sections: suffixes=%d providers=%d tools=%d families=%d models=%d",
			len(got.WindowSuffixes), len(got.Providers), len(got.Tools), len(got.Families), len(got.Models))
	}
	if CatalogETag(cat) != `"`+cat.Version+`"` {
		t.Fatalf("CatalogETag = %q, want %q", CatalogETag(cat), `"`+cat.Version+`"`)
	}
}

func TestETagMatches(t *testing.T) {
	t.Parallel()

	etag := `"v123"`
	cases := []struct {
		name        string
		ifNoneMatch string
		etag        string
		want        bool
	}{
		{name: "exact", ifNoneMatch: `"v123"`, etag: etag, want: true},
		{name: "weak", ifNoneMatch: `W/"v123"`, etag: etag, want: true},
		{name: "list", ifNoneMatch: `"other", W/"v123", "third"`, etag: etag, want: true},
		{name: "wildcard", ifNoneMatch: `*`, etag: etag, want: true},
		{name: "mismatch", ifNoneMatch: `"v999"`, etag: etag, want: false},
		{name: "weak_mismatch", ifNoneMatch: `W/"v999"`, etag: etag, want: false},
		{name: "empty_header", ifNoneMatch: ``, etag: etag, want: false},
		{name: "empty_etag", ifNoneMatch: `*`, etag: ``, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := ETagMatches(tc.ifNoneMatch, tc.etag); got != tc.want {
				t.Fatalf("ETagMatches(%q, %q) = %v, want %v", tc.ifNoneMatch, tc.etag, got, tc.want)
			}
		})
	}
}

func TestBuildCatalogResponseDeclaresAccount(t *testing.T) {
	t.Parallel()

	got := BuildCatalogResponse(domain.ShippedModelCatalog())
	wantAccount := map[string]string{
		"opencode": "openrouter",
		"pi":       "openrouter",
		"dsh":      "openrouter",
		"vibe":     "mistral",
		"grok":     "xai",
	}
	for tool, account := range wantAccount {
		if got.Tools[tool].Account != account {
			t.Fatalf("Tools[%q].Account = %q, want %q", tool, got.Tools[tool].Account, account)
		}
	}
	if got.Tools["claude-code"].Account != "" {
		t.Fatalf("Tools[claude-code].Account = %q, want none", got.Tools["claude-code"].Account)
	}

	fixture := &domain.ModelCatalog{Tools: map[string]domain.ToolSpec{
		"acme-cli": {DisplayName: "Acme CLI", Account: "acme"},
	}}
	projected := BuildCatalogResponse(fixture).Tools["acme-cli"]
	if projected.Account != "acme" {
		t.Fatalf("projected tool = %+v, want Account acme", projected)
	}
}
