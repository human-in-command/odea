package domain

import "strings"

// OfferModelAllowed lifts the free tier restrictions of the offer_policy only for a
// subscription known to be paid.
func (c *ModelCatalog) OfferModelAllowed(provider, modelID string, payer AllowancePayer, mode AccessMode) bool {
	model := strings.ToLower(strings.TrimSpace(modelID))
	if model == "" {
		return false
	}
	provKey := strings.ToLower(strings.TrimSpace(provider))
	spec, ok := c.Provider(provKey)
	if !ok || spec.OfferPolicy == nil {
		return true
	}
	pol := spec.OfferPolicy
	freeOnly := payer != AllowancePayerPaid || mode == AccessModeKeyless
	switch pol.Mode {
	case OfferPolicyFreeSuffixOrRouter:
		if !strings.HasPrefix(model, pol.RequiredPrefix) {
			return false
		}
		return !freeOnly && len(model) > len(pol.RequiredPrefix) ||
			(pol.FreeSuffix != "" && strings.HasSuffix(model, pol.FreeSuffix)) ||
			(pol.FreeRouter != "" && model == pol.FreeRouter)
	case OfferPolicyWhitelist:
		return c.offerWhitelistSet[provKey][model] ||
			!freeOnly && strings.HasPrefix(model, pol.RequiredPrefix) && len(model) > len(pol.RequiredPrefix)
	case OfferPolicyRequireProviderPrefix:
		return pol.RequiredPrefix != "" && strings.HasPrefix(model, pol.RequiredPrefix) && len(model) > len(pol.RequiredPrefix)
	case OfferPolicyRequireEndpointPrefix:
		slash := strings.IndexByte(model, '/')
		return slash > 0 && !strings.HasSuffix(model, "/")
	default:
		return true
	}
}
