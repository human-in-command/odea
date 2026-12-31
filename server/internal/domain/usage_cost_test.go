package domain

import (
	"math"
	"testing"
	"testing/fstest"

	"odea/shared/apiv3"
)

func approxEqual(a, b, tol float64) bool {
	return math.Abs(a-b) <= tol
}

func TestComputeSessionCostUSDModelsAndTiers(t *testing.T) {
	t.Parallel()

	t.Run("claude-opus-5-5 split and unsplit cache writes", func(t *testing.T) {
		t.Parallel()
		unsplit := ComputeSessionCostUSD(SessionCostInput{
			Tool:        "claude-code",
			Model:       "claude-opus-5-5",
			BillingTier: apiv3.BillingTierPaid,
			Input:       1_000_000,
			Output:      500_000,
			CacheRead:   2_000_000,
			CacheWrite:  1_000_000,
		})
		if unsplit == nil || !approxEqual(*unsplit, 22.4, 1e-9) {
			t.Fatalf("unsplit opus cost = %v, want 22.4", unsplit)
		}

		split5m := ComputeSessionCostUSD(SessionCostInput{
			Tool:         "claude-code",
			Model:        "claude-opus-5-5",
			BillingTier:  apiv3.BillingTierPaid,
			Input:        1_000_000,
			CacheWrite5m: int64Ptr(1_000_000),
			CacheWrite1h: int64Ptr(0),
		})
		if split5m == nil || !approxEqual(*split5m, 9.0, 1e-9) {
			t.Fatalf("5m split opus cost = %v, want 9.0", split5m)
		}

		mixed := ComputeSessionCostUSD(SessionCostInput{
			Model:        "claude-opus-5.5",
			BillingTier:  apiv3.BillingTierPaid,
			CacheWrite:   1_500_000,
			CacheWrite5m: int64Ptr(500_000),
			CacheWrite1h: int64Ptr(500_000),
			CacheRead:    1_000_000,
		})
		if mixed == nil || !approxEqual(*mixed, 10.7, 1e-9) {
			t.Fatalf("mixed alias opus cost = %v, want 10.7", mixed)
		}
	})

	t.Run("claude-sonnet-5-5 and claude-haiku-5-5 prompt tiers", func(t *testing.T) {
		t.Parallel()
		sonnet := ComputeSessionCostUSD(SessionCostInput{
			Tool:        "claude-code",
			Model:       "claude-sonnet-5-5",
			BillingTier: apiv3.BillingTierPaid,
			Input:       1_000_000,
			Output:      1_000_000,
			CacheRead:   1_000_000,
			CacheWrite:  1_000_000,
		})
		if sonnet == nil || !approxEqual(*sonnet, 16.1, 1e-9) {
			t.Fatalf("sonnet cost = %v, want 16.1", sonnet)
		}

		haikuNormal := ComputeSessionCostUSD(SessionCostInput{
			Tool:                "claude-code",
			Model:               "claude-haiku-5-5-medium",
			BillingTier:         apiv3.BillingTierPaid,
			Input:               1_000_000,
			Output:              1_000_000,
			CacheRead:           1_000_000,
			CacheWrite:          1_000_000,
			PromptTokensPerCall: int64Ptr(100_000),
		})
		if haikuNormal == nil || !approxEqual(*haikuNormal, 0.81, 1e-9) {
			t.Fatalf("haiku normal tier cost = %v, want 0.81", haikuNormal)
		}

		haikuLong := ComputeSessionCostUSD(SessionCostInput{
			Tool:                "claude-code",
			Model:               "claude-haiku-5-5",
			BillingTier:         apiv3.BillingTierPaid,
			Input:               1_000_000,
			Output:              1_000_000,
			CacheRead:           1_000_000,
			CacheWrite:          1_000_000,
			PromptTokensPerCall: int64Ptr(100_001),
		})
		if haikuLong == nil || !approxEqual(*haikuLong, 4.05, 1e-9) {
			t.Fatalf("haiku 5x tier cost = %v, want 4.05", haikuLong)
		}
	})

	t.Run("gemini, glm, tool TTL override, and lookup shapes", func(t *testing.T) {
		t.Parallel()
		gem := ComputeSessionCostUSD(SessionCostInput{
			Tool:        "gemini",
			Model:       "gemini-4-neon-high",
			BillingTier: apiv3.BillingTierPaid,
			Input:       1_000_000,
			Output:      1_000_000,
			CacheWrite:  1_000_000,
			CacheRead:   1_000_000,
		})
		if gem == nil || !approxEqual(*gem, 21.15, 1e-9) {
			t.Fatalf("gemini cost = %v, want 21.15", gem)
		}

		glm := ComputeSessionCostUSD(SessionCostInput{
			Tool:        "zcode",
			Model:       "account:zai-plan/GLM-5.3",
			BillingTier: apiv3.BillingTierPaid,
			Input:       1_000_000,
			Output:      1_000_000,
			CacheWrite:  1_000_000,
			CacheRead:   1_000_000,
		})
		if glm == nil || !approxEqual(*glm, 7.46, 1e-9) {
			t.Fatalf("glm cost = %v, want 7.46", glm)
		}

		opusOnGemini := ComputeSessionCostUSD(SessionCostInput{
			Tool:        "gemini",
			Model:       "claude-opus-5-5",
			BillingTier: apiv3.BillingTierPaid,
			CacheWrite:  1_000_000,
		})
		if opusOnGemini == nil || !approxEqual(*opusOnGemini, 4.0, 1e-9) {
			t.Fatalf("opus on gemini unsplit cw cost = %v, want 4.0", opusOnGemini)
		}

		wrapped := ComputeSessionCostUSD(SessionCostInput{
			Tool:        "claude-code",
			Model:       "us.anthropic.claude-opus-5-5-20261201[1m]",
			BillingTier: apiv3.BillingTierPaid,
			Input:       1_000_000,
		})
		if wrapped == nil || !approxEqual(*wrapped, 4.0, 1e-9) {
			t.Fatalf("wrapped opus cost = %v, want 4.0", wrapped)
		}
	})

	t.Run("billing tiers, unpriced models, and missing usage", func(t *testing.T) {
		t.Parallel()
		if got := ComputeSessionCostUSD(SessionCostInput{
			Model:       "claude-opus-5-5",
			BillingTier: apiv3.BillingTierPaid,
			HasUsage:    false,
		}); got != nil {
			t.Fatalf("no usage cost = %v, want nil", *got)
		}
		if got := ComputeSessionCostUSD(SessionCostInput{
			Model:       "claude-opus-5-5",
			BillingTier: apiv3.BillingTierLocal,
			HasUsage:    true,
			Input:       1_000_000,
		}); got != nil {
			t.Fatalf("local tier cost = %v, want nil", *got)
		}
		if got := ComputeSessionCostUSD(SessionCostInput{
			Model:       "unknown-model-99",
			BillingTier: apiv3.BillingTierFree,
			HasUsage:    true,
			Input:       1_000_000,
		}); got == nil || *got != 0.0 {
			t.Fatalf("free tier cost = %v, want 0.0", got)
		}
		if got := ComputeSessionCostUSD(SessionCostInput{
			Model:       "unknown-model-99",
			BillingTier: apiv3.BillingTierPaid,
			HasUsage:    true,
			Input:       1_000_000,
		}); got != nil {
			t.Fatalf("unpriced model cost = %v, want nil (never 0)", *got)
		}
		if got := ComputeSessionCostUSD(SessionCostInput{
			Model:       "grok-build",
			BillingTier: apiv3.BillingTierPaid,
			HasUsage:    true,
			Input:       1_000_000,
		}); got != nil {
			t.Fatalf("unpriced grok-build cost = %v, want nil", *got)
		}
	})
}

// Regression test for #1347: SessionQuotaWeight and ComputeSessionCostUSD must share one catalog table: pricing, cache ratios, cache-write TTLs and prompt-size tiers.
func TestSessionQuotaWeightUsesSingleCatalogTable(t *testing.T) {
	t.Parallel()

	cacheReadIn := SessionWeightInput{
		SessionID: 1,
		Tool:      "claude-code",
		Provider:  "anthropic",
		Model:     "claude-opus-5-5",
		CacheRead: 1_000_000,
	}
	freshIn := SessionWeightInput{
		SessionID: 2,
		Tool:      "claude-code",
		Provider:  "anthropic",
		Model:     "claude-opus-5-5",
		Input:     1_000_000,
	}
	wCR := SessionQuotaWeight(cacheReadIn)
	wFresh := SessionQuotaWeight(freshIn)
	costCR := ComputeSessionCostUSD(SessionCostInput{
		Tool: "claude-code", Model: "claude-opus-5-5", BillingTier: apiv3.BillingTierPaid, CacheRead: 1_000_000,
	})
	costFresh := ComputeSessionCostUSD(SessionCostInput{
		Tool: "claude-code", Model: "claude-opus-5-5", BillingTier: apiv3.BillingTierPaid, Input: 1_000_000,
	})
	if costCR == nil || costFresh == nil || wFresh <= 0 {
		t.Fatalf("unexpected nil cost or zero weight: costCR=%v costFresh=%v wFresh=%v", costCR, costFresh, wFresh)
	}
	weightRatio := wCR / wFresh
	costRatio := *costCR / *costFresh
	// The ratio comes from the catalog cache_read_ratio, not from a flat 0.10.
	if !approxEqual(weightRatio, 0.05, 1e-9) || !approxEqual(weightRatio, costRatio, 1e-9) {
		t.Fatalf("cache_read/input weight ratio = %v, cost ratio = %v, want 0.05", weightRatio, costRatio)
	}

	w5m := SessionQuotaWeight(SessionWeightInput{
		Tool: "claude-code", Model: "claude-opus-5-5", CacheWrite5m: int64Ptr(1_000_000), CacheWrite1h: int64Ptr(0),
	})
	w1h := SessionQuotaWeight(SessionWeightInput{
		Tool: "claude-code", Model: "claude-opus-5-5", CacheWrite5m: int64Ptr(0), CacheWrite1h: int64Ptr(1_000_000),
	})
	if !approxEqual(w5m/wFresh, 1.25, 1e-9) || !approxEqual(w1h/wFresh, 2.0, 1e-9) {
		t.Fatalf("cache write ratios: 5m=%v (want 1.25), 1h=%v (want 2.0)", w5m/wFresh, w1h/wFresh)
	}

	wSonnet := SessionQuotaWeight(SessionWeightInput{Tool: "claude-code", Model: "claude-sonnet-5-5", Input: 1_000_000})
	wHaiku := SessionQuotaWeight(SessionWeightInput{Tool: "claude-code", Model: "claude-haiku-5-5", Input: 1_000_000})
	if !approxEqual(wFresh/wSonnet, 2.0, 1e-9) || !approxEqual(wFresh/wHaiku, 40.0, 1e-9) {
		t.Fatalf("model ratios opus/sonnet=%v (want 2), opus/haiku=%v (want 40)", wFresh/wSonnet, wFresh/wHaiku)
	}
}

func TestSessionWeightAndCostFamilyAndLevelFallback(t *testing.T) {
	t.Cleanup(func() { LoadInstanceCatalog(nil) })

	fsys := fstest.MapFS{
		"catalog/families.json": &fstest.MapFile{Data: []byte(`{
			"schema_version": 1,
			"families": [
				{
					"id": "custom-fam",
					"prefix": "custom-fam-",
					"provider": "openai",
					"default_pricing": {
						"input_per_m": 2.5,
						"output_per_m": 12.5,
						"cache_write_5m_ratio": 1.25,
						"cache_write_1h_ratio": 2.0,
						"cache_read_ratio": 0.10,
						"default_cache_write_ttl": "5m"
					}
				}
			]
		}`)},
		"catalog/models.json": &fstest.MapFile{Data: []byte(`{
			"schema_version": 1,
			"models": {
				"custom-fam-unpriced": {
					"provider": "openai",
					"family": "custom-fam",
					"display_name": "Custom Family Model"
				}
			}
		}`)},
	}
	if problems := LoadInstanceCatalog(fsys); len(problems) != 0 {
		t.Fatalf("LoadInstanceCatalog problems: %v", problems)
	}

	famCost := ComputeSessionCostUSD(SessionCostInput{
		Model:       "custom-fam-unpriced",
		BillingTier: apiv3.BillingTierPaid,
		Input:       1_000_000,
		CacheWrite:  1_000_000,
	})
	if famCost == nil || !approxEqual(*famCost, 5.625, 1e-9) {
		t.Fatalf("concrete model family fallback cost = %v, want 5.625", famCost)
	}

	prefixWeight := SessionQuotaWeight(SessionWeightInput{
		Model: "custom-fam-99",
		Input: 1_000_000,
	})
	if !approxEqual(prefixWeight, 2_500_000, 1e-6) {
		t.Fatalf("prefix family fallback weight = %v, want 2500000", prefixWeight)
	}

	// Falls back strictly by closed cognitive level, with zero model-name substring matching.
	if got := SessionQuotaWeight(SessionWeightInput{
		Model: "unpriced-opus-xhigh",
		Level: string(apiv3.CognitiveLevelBasic),
		Input: 1000,
	}); !approxEqual(got, 600, 1e-9) {
		t.Fatalf("unpriced model with basic level weight = %v, want 600 (no name substring)", got)
	}
	if got := SessionQuotaWeight(SessionWeightInput{
		Model: "unpriced-haiku-mini-flash",
		Level: string(apiv3.CognitiveLevelMax),
		Input: 1000,
	}); !approxEqual(got, 2000, 1e-9) {
		t.Fatalf("unpriced model with max level weight = %v, want 2000 (no name substring)", got)
	}
}

func TestAttributeSessionQuotaSharesMixedPricedAndUnpriced(t *testing.T) {
	t.Parallel()

	accID := int64(42)
	deltas := map[int64]AccountQuotaDelta{
		42: {AccountID: 42, Provider: "anthropic", Window: "week", DeltaPct: 50.0, UncertaintyPct: 20},
	}
	sessions := []SessionWeightInput{
		{SessionID: 1, ToolAccountID: &accID, Tool: "claude-code", Provider: "anthropic", Model: "claude-opus-5-5", Input: 1_000_000},
		{SessionID: 2, ToolAccountID: &accID, Tool: "claude-code", Provider: "anthropic", Model: "unpriced-custom-model", Level: string(apiv3.CognitiveLevelStandard), Input: 1_000_000},
	}
	shares, byProv := AttributeSessionQuotaShares(deltas, sessions)
	if !approxEqual(shares[1], 40.0, 1e-9) || !approxEqual(shares[2], 10.0, 1e-9) {
		t.Fatalf("mixed priced/unpriced shares = %+v, want {1: 40, 2: 10} (4:1 micro-USD ratio)", shares)
	}
	if !approxEqual(byProv["anthropic"].WeightedTotal, 5_000_000, 1e-6) {
		t.Fatalf("WeightedTotal = %v, want 5000000 micro-USD", byProv["anthropic"].WeightedTotal)
	}

	unpriced1h := SessionQuotaWeight(SessionWeightInput{
		Tool:         "claude-code",
		Model:        "unpriced-custom-model",
		Level:        string(apiv3.CognitiveLevelStandard),
		CacheWrite:   1_000_000,
		CacheWrite1h: int64Ptr(1_000_000),
	})
	if !approxEqual(unpriced1h, 2_000_000, 1e-6) {
		t.Fatalf("unpriced 1h cache write weight = %v, want 2000000 micro-USD", unpriced1h)
	}
}

func TestComputeSessionCostAndQuotaRowByRowMinutes(t *testing.T) {
	t.Parallel()

	// The cost is summed row by row: a session-level mean of prompt tokens would stay at 1x and undercount Minute 1.
	minutes := []UsageCostMinute{
		{
			Bar: 0, Input: 100_000, Output: 50_000, CacheRead: 10_000,
			CacheWrite: 10_000, CacheWriteReported: true,
			Requests: 3, RequestsReported: true, PromptTokensPerCall: int64Ptr(40_000),
		},
		{
			Bar: 1, Input: 50_000, Output: 100_000, CacheRead: 50_000,
			CacheWrite: 50_000, CacheWriteReported: true,
			CacheWrite5m: int64Ptr(20_000), CacheWrite1h: int64Ptr(30_000),
			Requests: 1, RequestsReported: true, PromptTokensPerCall: int64Ptr(150_000),
		},
	}

	cost := ComputeSessionCostUSD(SessionCostInput{
		Tool:        "claude-code",
		Model:       "claude-haiku-5-5",
		BillingTier: apiv3.BillingTierPaid,
		HasUsage:    true,
		Input:       150_000,
		Output:      150_000,
		CacheRead:   60_000,
		CacheWrite:  60_000,
		Minutes:     minutes,
	})
	if cost == nil || !approxEqual(*cost, 0.3571, 1e-9) {
		t.Fatalf("row-by-row haiku cost = %v, want 0.3571", cost)
	}

	weight := SessionQuotaWeight(SessionWeightInput{
		Tool:       "claude-code",
		Model:      "claude-haiku-5-5",
		Input:      150_000,
		Output:     150_000,
		CacheRead:  60_000,
		CacheWrite: 60_000,
		Minutes:    minutes,
	})
	if !approxEqual(weight, 357_100, 1e-6) {
		t.Fatalf("row-by-row haiku quota weight = %v, want 357100 micro-USD", weight)
	}

	// Exact prompt tokens must be used: a rounded per-call mean would stay at 1x at the 100k tier boundary.
	roundedMean := int64(100_000)
	exactSum := int64(200_001)
	exactCost := ComputeSessionCostUSD(SessionCostInput{
		Tool:        "claude-code",
		Model:       "claude-haiku-5-5",
		BillingTier: apiv3.BillingTierPaid,
		HasUsage:    true,
		Minutes: []UsageCostMinute{{
			Bar: 0, Input: 1_000_000, Requests: 2, RequestsReported: true,
			PromptTokens: &exactSum, PromptTokensPerCall: &roundedMean,
		}},
	})
	if exactCost == nil || !approxEqual(*exactCost, 0.50, 1e-9) {
		t.Fatalf("exact prompt_tokens tier crossing cost = %v, want 0.50 (5x of $0.10)", exactCost)
	}
}
