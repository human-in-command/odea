package domain

import "odea/shared/apiv3"

func CacheRatiosOf(pricings []ModelPricingSpec) *apiv3.CatalogCacheRatios {
	var out apiv3.CatalogCacheRatios
	for _, pricing := range pricings {
		out.Write5m = widenRatio(out.Write5m, pricing.CacheWrite5mRatio)
		out.Write1h = widenRatio(out.Write1h, pricing.CacheWrite1hRatio)
		out.Read = widenRatio(out.Read, pricing.CacheReadRatio)
	}
	if out.Write5m == nil && out.Write1h == nil && out.Read == nil {
		return nil
	}
	return &out
}

func widenRatio(acc *apiv3.CatalogRatioRange, ratio float64) *apiv3.CatalogRatioRange {
	if ratio <= 0 {
		return acc
	}
	if acc == nil {
		return &apiv3.CatalogRatioRange{Min: ratio, Max: ratio}
	}
	acc.Min = min(acc.Min, ratio)
	acc.Max = max(acc.Max, ratio)
	return acc
}

func (c *ModelCatalog) providerCacheRatios(provider string) *apiv3.CatalogCacheRatios {
	var pricings []ModelPricingSpec
	for _, spec := range c.Models {
		if spec.Provider != provider {
			continue
		}
		if spec.Pricing != nil {
			pricings = append(pricings, *spec.Pricing)
		} else if fam, ok := c.familyDefaultPricingByID(spec.Family); ok {
			pricings = append(pricings, fam)
		}
	}
	return CacheRatiosOf(pricings)
}
