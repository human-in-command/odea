package apiv3

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCatalogEnumsValid(t *testing.T) {
	t.Parallel()

	for _, r := range AllCatalogReliabilities() {
		if !r.Valid() {
			t.Fatalf("CatalogReliability(%q).Valid() = false", r)
		}
	}
	if CatalogReliability("guessed").Valid() {
		t.Fatal("CatalogReliability(guessed).Valid() = true, want false")
	}

	for _, n := range AllMetricNatures() {
		if !n.Valid() {
			t.Fatalf("MetricNature(%q).Valid() = false", n)
		}
	}
	if MetricNature("tokens").Valid() {
		t.Fatal("MetricNature(tokens).Valid() = true, want false")
	}

	for _, m := range AllOfferPolicyModes() {
		if !m.Valid() {
			t.Fatalf("OfferPolicyMode(%q).Valid() = false", m)
		}
	}
	if OfferPolicyMode("block_all").Valid() {
		t.Fatal("OfferPolicyMode(block_all).Valid() = true, want false")
	}

	for _, e := range AllEffortLevels() {
		if !e.Valid() {
			t.Fatalf("EffortLevel(%q).Valid() = false", e)
		}
	}
	if EffortLevel("extreme").Valid() {
		t.Fatal("EffortLevel(extreme).Valid() = true, want false")
	}
}

func TestModelCatalogResponseJSONRoundTrip(t *testing.T) {
	t.Parallel()

	empty := ModelCatalogResponse{
		Version:        "v1",
		WindowSuffixes: map[string]CatalogContextWindow{},
		Providers:      map[string]CatalogProvider{},
		Tools:          map[string]CatalogTool{},
		Families:       []CatalogModelFamily{},
		Models:         map[string]CatalogModel{},
	}
	rawEmpty, err := json.Marshal(empty)
	if err != nil {
		t.Fatalf("marshal empty catalog: %v", err)
	}
	if strings.Contains(string(rawEmpty), ":null") {
		t.Fatalf("expected non-null empty collections, got %s", rawEmpty)
	}

	sample := ModelCatalogResponse{
		Version:           "0123456789abcdef",
		CanonicalPrefixes: []string{"m-"},
		WindowSuffixes: map[string]CatalogContextWindow{
			"[1m]": {Tokens: 1_000_000, Reliability: CatalogReliabilityOfficial, Source: "suffix"},
		},
		Providers: map[string]CatalogProvider{
			"p1": {
				DisplayName:  "Provider One",
				ScopeOrder:   []string{"", "fast"},
				DefaultScope: "fast",
				OfferPolicy: &CatalogOfferPolicy{
					Mode:           OfferPolicyFreeSuffixOrRouter,
					RequiredPrefix: "p1/",
					FreeSuffix:     ":free",
					FreeRouter:     "p1/auto/free",
				},
			},
		},
		Tools: map[string]CatalogTool{
			"t1": {
				DisplayName:               "Tool One",
				Family:                    "fam",
				Icon:                      "icon",
				Engine:                    "eng",
				NativeProvider:            "p1",
				Aliases:                   []string{"tool1"},
				MultiProvider:             true,
				AutoOrder:                 1,
				Connectable:               true,
				AutoRead:                  true,
				DefaultMetricNature:       MetricNatureFill,
				SupportsWorktreeIsolation: true,
				AcceptedEfforts:           []EffortLevel{EffortLevelLow, EffortLevelHigh},
				FallbackModels:            []string{"m1"},
				DefaultModel:              "m1",
				PromptCache: &CatalogPromptCache{
					Choices: []PromptCacheChoice{PromptCacheChoice1h},
				},
			},
		},
		Families: []CatalogModelFamily{
			{
				ID:                "fam-1",
				Prefix:            "m-",
				ExcludeSubstrings: []string{"mini"},
				Provider:          "p1",
				QuotaScopes:       map[string]string{"p1": "fast"},
				ContextWindow:     &CatalogContextWindow{Tokens: 200_000, Reliability: CatalogReliabilityObserved},
			},
		},
		Models: map[string]CatalogModel{
			"m1": {
				Provider:       "p1",
				Family:         "fam-1",
				DisplayName:    "Model One",
				Aliases:        []string{"m-one"},
				QuotaScopes:    map[string]string{"p1": "fast"},
				RetiredInTools: []string{"legacy"},
				ContextWindow:  &CatalogContextWindow{Tokens: 200_000, Reliability: CatalogReliabilityOfficial},
			},
		},
	}

	raw, err := json.Marshal(sample)
	if err != nil {
		t.Fatalf("marshal sample catalog: %v", err)
	}
	var roundTrip ModelCatalogResponse
	if err := json.Unmarshal(raw, &roundTrip); err != nil {
		t.Fatalf("unmarshal sample catalog: %v", err)
	}
	if roundTrip.Version != sample.Version ||
		len(roundTrip.CanonicalPrefixes) != 1 ||
		roundTrip.CanonicalPrefixes[0] != "m-" ||
		roundTrip.WindowSuffixes["[1m]"].Tokens != 1_000_000 ||
		roundTrip.Providers["p1"].OfferPolicy.Mode != OfferPolicyFreeSuffixOrRouter ||
		roundTrip.Tools["t1"].DefaultMetricNature != MetricNatureFill ||
		len(roundTrip.Families) != 1 ||
		roundTrip.Models["m1"].DisplayName != "Model One" {
		t.Fatalf("round-trip mismatch: %+v", roundTrip)
	}
	cache := roundTrip.Tools["t1"].PromptCache
	if cache == nil || cache.Choices[0] != PromptCacheChoice1h {
		t.Fatalf("prompt cache round-trip: %+v", cache)
	}
}

func TestPromptCacheClosedLists(t *testing.T) {
	for _, s := range AllPromptCacheSetters() {
		if !s.Valid() {
			t.Errorf("PromptCacheSetter(%q).Valid() = false", s)
		}
	}
	for _, c := range AllPromptCacheChoices() {
		if !c.Valid() {
			t.Errorf("PromptCacheChoice(%q).Valid() = false", c)
		}
	}
	for _, precision := range AllCachePrecisions() {
		if !precision.Valid() {
			t.Errorf("CachePrecision(%q).Valid() = false", precision)
		}
	}
	for _, origin := range AllCacheLifetimeOrigins() {
		if !origin.Valid() {
			t.Errorf("CacheLifetimeOrigin(%q).Valid() = false", origin)
		}
	}
	if CachePrecision("lru").Valid() || CacheLifetimeOrigin("guess").Valid() {
		t.Error("a value off the cache lifetime lists is accepted")
	}
	if PromptCacheSetter("tool").Valid() || PromptCacheChoice("2h").Valid() {
		t.Error("a value off the list is valid")
	}
}
