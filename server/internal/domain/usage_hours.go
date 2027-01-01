package domain

import "slices"

func PromptPriceSteps() []int64 {
	return ActiveModelCatalog().promptThresholds()
}

func (c *ModelCatalog) promptThresholds() []int64 {
	thresholds := []int64{}
	add := func(pricing *ModelPricingSpec) {
		if pricing == nil {
			return
		}
		for _, tier := range pricing.PromptTiers {
			thresholds = append(thresholds, int64(tier.AboveTokens))
		}
	}
	for _, model := range c.Models {
		add(model.Pricing)
	}
	for _, family := range c.Families {
		add(family.DefaultPricing)
	}
	slices.Sort(thresholds)
	return slices.Compact(thresholds)
}
