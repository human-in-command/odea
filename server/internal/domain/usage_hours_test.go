package domain

import (
	"slices"
	"testing"
)

func TestPromptThresholdsAreTheCatalogPriceSteps(t *testing.T) {
	catalog := &ModelCatalog{
		Models: map[string]ModelSpec{
			"one": {Pricing: &ModelPricingSpec{PromptTiers: []PromptTierSpec{{AboveTokens: 272_000}, {AboveTokens: 512_000}}}},
			"two": {},
		},
		Families: []ModelFamilySpec{{DefaultPricing: &ModelPricingSpec{PromptTiers: []PromptTierSpec{{AboveTokens: 200_000}, {AboveTokens: 272_000}}}}},
	}
	if got := catalog.promptThresholds(); !slices.Equal(got, []int64{200_000, 272_000, 512_000}) {
		t.Fatalf("thresholds %v", got)
	}
}
