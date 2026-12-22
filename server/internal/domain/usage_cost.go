package domain

import (
	"strings"
	"time"

	"odea/shared/apiv3"
)

// Pure single-table API-equivalent USD cost and quota-share weight calculation
// backed by ModelCatalog pricing, cache ratios, cache-write TTLs, and prompt tiers.

// UsageCostMinute holds one activity_minutes row's token counters, cache-write
// TTL split, and request-weighted prompt tokens per call for finest-grain
// cost and quota-share calculation.
type UsageCostMinute struct {
	Minute              time.Time
	Bar                 int64
	Input               int64
	Output              int64
	CacheRead           int64
	CacheWrite          int64
	CacheWriteReported  bool
	CacheWrite5m        *int64
	CacheWrite1h        *int64
	Requests            int64
	RequestsReported    bool
	PromptTokens        *int64
	PromptTokensPerCall *int64
}

// SessionCostInput provides the measured token counters and metadata needed to
// compute a session's theoretical API-equivalent cost in USD from the catalog.
type SessionCostInput struct {
	Tool                string
	Provider            string
	Model               string
	BillingTier         apiv3.BillingTier
	HasUsage            bool
	Input               int64
	Output              int64
	CacheRead           int64
	CacheWrite          int64
	CacheWrite5m        *int64
	CacheWrite1h        *int64
	PromptTokens        *int64
	Requests            int64
	PromptTokensPerCall *int64
	Minutes             []UsageCostMinute
}

// ComputeSessionCostUSD calculates the theoretical API-equivalent cost in USD
// from the active catalog. Returns nil when no usage is measured, for local
// accounts, or when the model has no pricing entry; returns 0.0 for free accounts.
func ComputeSessionCostUSD(in SessionCostInput) *float64 {
	return ActiveModelCatalog().ComputeSessionCostUSD(in)
}

func computeMeasureTotalsCostUSD(
	tool, provider string,
	model *string,
	billingTier *apiv3.BillingTier,
	m apiv3.UsageMeasureTotals,
	costMinutes []UsageCostMinute,
) *float64 {
	var tier apiv3.BillingTier
	if billingTier != nil {
		tier = *billingTier
	}
	var inTok, outTok, crTok, cwTok int64
	if m.Input != nil {
		inTok = *m.Input
	}
	if m.Output != nil {
		outTok = *m.Output
	}
	if m.CacheRead != nil {
		crTok = *m.CacheRead
	}
	if m.CacheWrite != nil {
		cwTok = *m.CacheWrite
	}
	var modelStr string
	if model != nil {
		modelStr = *model
	}
	return ComputeSessionCostUSD(SessionCostInput{
		Tool:        tool,
		Provider:    provider,
		Model:       modelStr,
		BillingTier: tier,
		HasUsage:    m.Calls != nil && *m.Calls > 0,
		Input:       inTok,
		Output:      outTok,
		CacheRead:   crTok,
		CacheWrite:  cwTok,
		Minutes:     costMinutes,
	})
}

func costMinutesForRange(minutes []UsageCostMinute, hasSlice bool, startBar, endBar int) []UsageCostMinute {
	if !hasSlice || len(minutes) == 0 {
		return minutes
	}
	out := make([]UsageCostMinute, 0, len(minutes))
	for _, m := range minutes {
		if int(m.Bar) >= startBar && int(m.Bar) <= endBar {
			out = append(out, m)
		}
	}
	return out
}

// ComputeSessionCostUSD calculates the theoretical API-equivalent cost in USD
// using this catalog snapshot.
func (c *ModelCatalog) ComputeSessionCostUSD(in SessionCostInput) *float64 {
	if !hasMeasuredSessionUsage(in) {
		return nil
	}
	if in.BillingTier == apiv3.BillingTierLocal {
		return nil
	}
	if in.BillingTier == apiv3.BillingTierFree {
		zero := 0.0
		return &zero
	}
	pricing, defaultTTL, ok := c.ResolveModelPricing(in.Model, in.Tool)
	if !ok {
		return nil
	}
	micros := computeInputMicrosUSD(
		pricing, defaultTTL,
		in.Input, in.Output, in.CacheRead, in.CacheWrite,
		in.CacheWrite5m, in.CacheWrite1h, in.PromptTokens, in.Requests, in.PromptTokensPerCall,
		in.Minutes,
	)
	usd := micros / 1e6
	return &usd
}

// unpricedFallbackPricing is the standard-tier USD-per-million reference pricing
// used when a model has no catalog or family pricing, keeping ComputeSessionQuotaWeight
// in micro-USD across both priced and unpriced sessions.
var unpricedFallbackPricing = ModelPricingSpec{
	InputPerM:            1.0,
	OutputPerM:           5.0,
	CacheWrite5mRatio:    1.25,
	CacheWrite1hRatio:    2.0,
	CacheReadRatio:       0.10,
	DefaultCacheWriteTTL: CacheWriteTTL5m,
}

// ComputeSessionQuotaWeightBreakdown returns the total quota weight in
// micro-USD alongside the portions coming from unpriced models and from
// unsplit cache writes (where CacheWrite > 0 without a 5m/1h split).
// Neither portion is converted into guessed margin weights.
func (c *ModelCatalog) ComputeSessionQuotaWeightBreakdown(in SessionWeightInput) (total, unpriced, unsplit float64) {
	pricing, defaultTTL, priced := c.ResolveModelPricing(in.Model, in.Tool)
	if !priced {
		pricing = unpricedFallbackPricing
		defaultTTL = effectiveCacheWriteTTL(c, unpricedFallbackPricing, in.Tool)
	}
	if len(in.Minutes) == 0 {
		return sessionAggregateWeight(in, pricing, defaultTTL, priced)
	}
	return sessionMinutesWeight(in, pricing, defaultTTL, priced)
}

// sessionAggregateWeight weighs a session that carries only whole-session totals.
func sessionAggregateWeight(in SessionWeightInput, pricing ModelPricingSpec, defaultTTL CacheWriteTTL, priced bool) (total, unpriced, unsplit float64) {
	w := computeTokenCostMicrosUSD(
		pricing, defaultTTL,
		in.Input, in.Output, in.CacheRead, in.CacheWrite,
		in.CacheWrite5m, in.CacheWrite1h, in.PromptTokens, in.Requests, in.PromptTokensPerCall,
	)
	if !priced && w > 0 {
		w *= levelFallbackWeightMultiplier(in.Level)
	}
	if w <= 0 {
		return 0, 0, 0
	}
	if !priced {
		unpriced = w
	}
	if in.CacheWrite > 0 && in.CacheWrite5m == nil && in.CacheWrite1h == nil {
		unsplit = w
	}
	return w, unpriced, unsplit
}

// sessionMinutesWeight sums the per-minute weights of a session.
func sessionMinutesWeight(in SessionWeightInput, pricing ModelPricingSpec, defaultTTL CacheWriteTTL, priced bool) (total, unpriced, unsplit float64) {
	for _, m := range in.Minutes {
		cw := int64(0)
		if m.CacheWriteReported || m.CacheWrite > 0 {
			cw = m.CacheWrite
		}
		reqs := int64(0)
		if m.RequestsReported || m.Requests > 0 {
			reqs = m.Requests
		}
		w := computeTokenCostMicrosUSD(
			pricing, defaultTTL,
			m.Input, m.Output, m.CacheRead, cw,
			m.CacheWrite5m, m.CacheWrite1h, m.PromptTokens, reqs, m.PromptTokensPerCall,
		)
		if !priced && w > 0 {
			w *= levelFallbackWeightMultiplier(in.Level)
		}
		if w <= 0 {
			continue
		}
		total += w
		if cw > 0 && m.CacheWrite5m == nil && m.CacheWrite1h == nil {
			unsplit += w
		}
	}
	if !priced {
		unpriced = total
	}
	return total, unpriced, unsplit
}

// ComputeMinuteQuotaWeight computes one activity minute's quota weight in
// micro-USD using the single catalog table (or level fallback when unpriced).
func (c *ModelCatalog) ComputeMinuteQuotaWeight(tool, model, level string, m UsageCostMinute) float64 {
	total, _, _ := c.ComputeSessionQuotaWeightBreakdown(SessionWeightInput{
		Tool:    tool,
		Model:   model,
		Level:   level,
		Minutes: []UsageCostMinute{m},
	})
	return total
}

// ComputeSessionQuotaWeight computes a session's relative quota consumption
// weight in micro-USD from the catalog's single pricing and cache-ratio table
// when priced, or from unpricedFallbackPricing scaled by the closed cognitive
// level multiplier when unpriced.
func (c *ModelCatalog) ComputeSessionQuotaWeight(in SessionWeightInput) float64 {
	total, _, _ := c.ComputeSessionQuotaWeightBreakdown(in)
	return total
}

// ResolveModelPricing resolves the pricing specification and effective default
// cache-write TTL for (model, tool), checking concrete models (with aliases,
// effort-suffix, and date-suffix stripping) before falling back to family pricing.
func (c *ModelCatalog) ResolveModelPricing(model, tool string) (ModelPricingSpec, CacheWriteTTL, bool) {
	if c == nil {
		return ModelPricingSpec{}, "", false
	}
	candidates := pricingLookupCandidates(c, model)
	if len(candidates) == 0 {
		return ModelPricingSpec{}, "", false
	}
	for _, cand := range candidates {
		if _, spec, ok := c.Model(cand); ok {
			if spec.Pricing != nil {
				return *spec.Pricing, effectiveCacheWriteTTL(c, *spec.Pricing, tool), true
			}
			if spec.Family != "" {
				if p, ok := c.familyDefaultPricingByID(spec.Family); ok {
					return p, effectiveCacheWriteTTL(c, p, tool), true
				}
			}
		}
	}
	for _, cand := range candidates {
		if fam, ok := c.MatchFamily(cand); ok && fam.DefaultPricing != nil {
			return *fam.DefaultPricing, effectiveCacheWriteTTL(c, *fam.DefaultPricing, tool), true
		}
	}
	return ModelPricingSpec{}, "", false
}

func (c *ModelCatalog) familyDefaultPricingByID(familyID string) (ModelPricingSpec, bool) {
	for _, fam := range c.Families {
		if fam.ID == familyID && fam.DefaultPricing != nil {
			return *fam.DefaultPricing, true
		}
	}
	return ModelPricingSpec{}, false
}

// MultiplierForPromptTokens returns the prompt-size pricing multiplier for a
// single request with promptTokens input+cache tokens.
func (p ModelPricingSpec) MultiplierForPromptTokens(promptTokens int64) float64 {
	mult := 1.0
	for _, tier := range p.PromptTiers {
		if promptTokens > int64(tier.AboveTokens) {
			mult = tier.Multiplier
		}
	}
	return mult
}

func effectiveCacheWriteTTL(c *ModelCatalog, pricing ModelPricingSpec, tool string) CacheWriteTTL {
	ttl := CacheWriteTTL5m
	if pricing.DefaultCacheWriteTTL != "" {
		ttl = pricing.DefaultCacheWriteTTL
	}
	if t, ok := c.Tool(tool); ok && t.DefaultCacheWriteTTL != "" {
		ttl = t.DefaultCacheWriteTTL
	}
	return ttl
}

func pricingLookupCandidates(c *ModelCatalog, model string) []string {
	m := strings.ToLower(strings.TrimSpace(model))
	m = strings.TrimSuffix(m, "[1m]")
	m = strings.TrimSpace(m)
	if m == "" {
		return nil
	}
	bare := BareModelID(m)
	canon := c.CanonicalModelID(m)
	rawShapes := []string{
		m,
		BaseModelID(m),
		bare,
		BaseModelID(bare),
		canon,
		BaseModelID(canon),
	}
	seen := make(map[string]bool, len(rawShapes)*2)
	out := make([]string, 0, len(rawShapes)*2)
	add := func(s string) {
		if s == "" || seen[s] {
			return
		}
		seen[s] = true
		out = append(out, s)
	}
	for _, s := range rawShapes {
		add(s)
		if stripped := stripPricingDateSuffix(s); stripped != s {
			add(stripped)
		}
	}
	return out
}

func stripPricingDateSuffix(s string) string {
	// Strip a trailing "-YYYYMMDD" (8 ASCII digits) without regexes.
	if len(s) <= 9 || s[len(s)-9] != '-' {
		return s
	}
	tail := s[len(s)-8:]
	for i := 0; i < len(tail); i++ {
		if tail[i] < '0' || tail[i] > '9' {
			return s
		}
	}
	return s[:len(s)-9]
}

func hasMeasuredSessionUsage(in SessionCostInput) bool {
	if in.HasUsage {
		return true
	}
	for _, m := range in.Minutes {
		if m.Input > 0 || m.Output > 0 || m.CacheRead > 0 || m.CacheWrite > 0 ||
			(m.CacheWrite5m != nil && *m.CacheWrite5m > 0) ||
			(m.CacheWrite1h != nil && *m.CacheWrite1h > 0) {
			return true
		}
	}
	return in.Input > 0 || in.Output > 0 || in.CacheRead > 0 || in.CacheWrite > 0 ||
		(in.CacheWrite5m != nil && *in.CacheWrite5m > 0) ||
		(in.CacheWrite1h != nil && *in.CacheWrite1h > 0)
}

func computeInputMicrosUSD(
	pricing ModelPricingSpec,
	defaultTTL CacheWriteTTL,
	inTok, outTok, crTok, cwTok int64,
	cw5mPtr, cw1hPtr, promptTokens *int64,
	requests int64,
	promptTokensPerCall *int64,
	minutes []UsageCostMinute,
) float64 {
	if len(minutes) == 0 {
		return computeTokenCostMicrosUSD(
			pricing, defaultTTL,
			inTok, outTok, crTok, cwTok,
			cw5mPtr, cw1hPtr, promptTokens, requests, promptTokensPerCall,
		)
	}
	var total float64
	for _, m := range minutes {
		cw := int64(0)
		if m.CacheWriteReported || m.CacheWrite > 0 {
			cw = m.CacheWrite
		}
		reqs := int64(0)
		if m.RequestsReported || m.Requests > 0 {
			reqs = m.Requests
		}
		total += computeTokenCostMicrosUSD(
			pricing, defaultTTL,
			m.Input, m.Output, m.CacheRead, cw,
			m.CacheWrite5m, m.CacheWrite1h, m.PromptTokens, reqs, m.PromptTokensPerCall,
		)
	}
	return total
}

func clampNonNeg(v int64) int64 {
	if v < 0 {
		return 0
	}
	return v
}

func splitCacheWriteTokens(totalCW int64, cw5mPtr, cw1hPtr *int64, defaultTTL CacheWriteTTL) (cw5m, cw1h, cwNone int64) {
	total := clampNonNeg(totalCW)
	if cw5mPtr != nil || cw1hPtr != nil {
		if cw5mPtr != nil {
			cw5m = clampNonNeg(*cw5mPtr)
		}
		if cw1hPtr != nil {
			cw1h = clampNonNeg(*cw1hPtr)
		}
		if rem := total - (cw5m + cw1h); rem > 0 {
			a5, a1, an := allocateCacheWriteByTTL(rem, defaultTTL)
			cw5m += a5
			cw1h += a1
			cwNone += an
		}
		return cw5m, cw1h, cwNone
	}
	return allocateCacheWriteByTTL(total, defaultTTL)
}

func allocateCacheWriteByTTL(tokens int64, ttl CacheWriteTTL) (cw5m, cw1h, cwNone int64) {
	switch ttl {
	case CacheWriteTTL1h:
		return 0, tokens, 0
	case CacheWriteTTLNone:
		return 0, 0, tokens
	default:
		return tokens, 0, 0
	}
}

func (p ModelPricingSpec) multiplierForPromptCounters(promptTokens *int64, requests int64, promptTokensPerCall *int64) float64 {
	// Prefer exact cumulative prompt tokens divided by requests (exact rational
	// comparison without integer rounding) when both are present and positive.
	if promptTokens != nil && requests > 0 {
		q := *promptTokens / requests
		r := *promptTokens % requests
		mult := 1.0
		for _, tier := range p.PromptTiers {
			above := int64(tier.AboveTokens)
			if q > above || (q == above && r > 0) {
				mult = tier.Multiplier
			}
		}
		return mult
	}
	if promptTokensPerCall != nil && *promptTokensPerCall > 0 {
		return p.MultiplierForPromptTokens(*promptTokensPerCall)
	}
	return 1.0
}

func computeTokenCostMicrosUSD(
	pricing ModelPricingSpec,
	defaultTTL CacheWriteTTL,
	inTok, outTok, crTok, cwTok int64,
	cw5mPtr, cw1hPtr, promptTokens *int64,
	requests int64,
	promptTokensPerCall *int64,
) float64 {
	in := float64(clampNonNeg(inTok))
	out := float64(clampNonNeg(outTok))
	cr := float64(clampNonNeg(crTok))
	cw5m, cw1h, cwNone := splitCacheWriteTokens(cwTok, cw5mPtr, cw1hPtr, defaultTTL)

	base := in*pricing.InputPerM +
		float64(cw5m)*pricing.InputPerM*pricing.CacheWrite5mRatio +
		float64(cw1h)*pricing.InputPerM*pricing.CacheWrite1hRatio +
		float64(cwNone)*pricing.InputPerM +
		cr*pricing.InputPerM*pricing.CacheReadRatio +
		out*pricing.OutputPerM
	if base <= 0 {
		return 0
	}
	return base * pricing.multiplierForPromptCounters(promptTokens, requests, promptTokensPerCall)
}

func levelFallbackWeightMultiplier(level string) float64 {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case string(apiv3.CognitiveLevelMax), string(apiv3.CognitiveLevelExpert), "ultimate":
		return 2.0
	case string(apiv3.CognitiveLevelAdvanced):
		return 1.3
	case string(apiv3.CognitiveLevelBasic):
		return 0.6
	case string(apiv3.CognitiveLevelStandard):
		return 1.0
	default:
		return 1.0
	}
}
