package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strings"

	"odea/shared/apiv3"
	"odea/shared/modellookup"
)

func validateProvidersFile(f catalogProvidersFile) error {
	if f.SchemaVersion != CatalogSchemaVersion {
		return fmt.Errorf("unsupported schema_version %d (want %d)", f.SchemaVersion, CatalogSchemaVersion)
	}
	for key, p := range f.Providers {
		if err := validateProviderEntry(key, p); err != nil {
			return err
		}
	}
	return nil
}

func validateProviderEntry(key string, p ProviderSpec) error {
	slug := strings.ToLower(strings.TrimSpace(key))
	if slug == "" {
		return fmt.Errorf("empty provider key")
	}
	if p.Disabled {
		return nil
	}
	if strings.TrimSpace(p.DisplayName) == "" {
		return fmt.Errorf("provider %q: missing display_name", key)
	}
	if p.CautionFactor < 0 || p.QuotaReadIntervalS < 0 || p.QuotaReadFastIntervalS < 0 {
		return fmt.Errorf("provider %q: negative caution_factor or quota_read_interval", key)
	}
	if p.MaxGuardPolicy != "" && !p.MaxGuardPolicy.Valid() {
		return fmt.Errorf("provider %q: invalid max_guard_policy %q", key, p.MaxGuardPolicy)
	}
	if p.PrimaryQuotaWindow != nil {
		if strings.TrimSpace(p.PrimaryQuotaWindow.Window) == "" || p.PrimaryQuotaWindow.DefaultUncertaintyPct < 0 {
			return fmt.Errorf("provider %q: invalid primary_quota_window", key)
		}
	}
	if p.OfferPolicy != nil && !p.OfferPolicy.Mode.Valid() {
		return fmt.Errorf("provider %q: invalid offer_policy mode %q", key, p.OfferPolicy.Mode)
	}
	for _, mode := range p.AccessModes {
		if !mode.Valid() {
			return fmt.Errorf("provider %q: invalid access_modes entry %q", key, mode)
		}
	}
	if err := validateProviderCache(key, p.PromptCache); err != nil {
		return err
	}
	return validateIndependentQuotaPools(key, p)
}

func validateIndependentQuotaPools(key string, p ProviderSpec) error {
	seen := make(map[string]bool, len(p.IndependentQuotaPools))
	for _, pool := range p.IndependentQuotaPools {
		if pool == "" || strings.TrimSpace(pool) != pool || strings.ToLower(pool) != pool {
			return fmt.Errorf("provider %q: independent_quota_pools entry %q is not a lowercase scope name", key, pool)
		}
		if len(pool) > MaxIndependentQuotaPoolKeyLen {
			return fmt.Errorf("provider %q: independent_quota_pools entry %q exceeds %d characters", key, pool, MaxIndependentQuotaPoolKeyLen)
		}
		if seen[pool] {
			return fmt.Errorf("provider %q: duplicate independent_quota_pools entry %q", key, pool)
		}
		seen[pool] = true
		if len(p.ScopeOrder) > 0 && !slices.Contains(p.ScopeOrder, pool) {
			return fmt.Errorf("provider %q: independent_quota_pools entry %q missing from scope_order", key, pool)
		}
	}
	return nil
}

func validateToolsFile(f catalogToolsFile) error {
	if f.SchemaVersion != CatalogSchemaVersion {
		return fmt.Errorf("unsupported schema_version %d (want %d)", f.SchemaVersion, CatalogSchemaVersion)
	}
	for key, t := range f.Tools {
		if err := validateToolEntry(key, t); err != nil {
			return err
		}
	}
	return nil
}

func validateToolEntry(key string, t ToolSpec) error {
	slug := strings.ToLower(strings.TrimSpace(key))
	if slug == "" {
		return fmt.Errorf("empty tool key")
	}
	if t.Disabled {
		return nil
	}
	if strings.TrimSpace(t.DisplayName) == "" {
		return fmt.Errorf("tool %q: missing display_name", key)
	}
	if t.AgentSlug != nil && !isValidAgentSlug(*t.AgentSlug) {
		return fmt.Errorf("tool %q: invalid agent_slug %q (must match ^[a-z0-9-]+$)", key, *t.AgentSlug)
	}
	if t.DefaultMetricNature != "" && !t.DefaultMetricNature.Valid() {
		return fmt.Errorf("tool %q: invalid default_metric_nature %q", key, t.DefaultMetricNature)
	}
	if t.DefaultCacheWriteTTL != "" && !t.DefaultCacheWriteTTL.Valid() {
		return fmt.Errorf("tool %q: invalid default_cache_write_ttl %q", key, t.DefaultCacheWriteTTL)
	}
	if err := validatePromptCache(key, t.PromptCache); err != nil {
		return err
	}
	if t.AutoOrder < 0 {
		return fmt.Errorf("tool %q: negative auto_order", key)
	}
	for _, eff := range t.AcceptedEfforts {
		if !EffortLevel(strings.ToLower(strings.TrimSpace(eff))).Valid() {
			return fmt.Errorf("tool %q: invalid accepted_effort %q", key, eff)
		}
	}
	return nil
}

func validatePromptCache(tool string, spec *PromptCacheSpec) error {
	if spec == nil {
		return nil
	}
	return validateCacheFigures(fmt.Sprintf("tool %q", tool), spec.Choices, len(spec.Choices) > 0, spec.Source)
}

func validateProviderCache(provider string, byAccess map[ToolAccountType]ProviderCacheSpec) error {
	for access, spec := range byAccess {
		owner := fmt.Sprintf("provider %q access %q", provider, access)
		if !access.Valid() {
			return fmt.Errorf("%s: invalid prompt_cache access", owner)
		}
		if spec.SetBy != "" && !spec.SetBy.Valid() {
			return fmt.Errorf("%s: invalid prompt_cache set_by %q", owner, spec.SetBy)
		}
		if len(spec.Choices) > 0 && spec.SetBy != PromptCacheSetByClient {
			return fmt.Errorf("%s: prompt_cache choices require set_by %q", owner, PromptCacheSetByClient)
		}
		for _, lifetime := range []*apiv3.CacheLifetime{spec.Usual, spec.PastLimit} {
			if err := validateCacheLifetime(owner, lifetime); err != nil {
				return err
			}
		}
		figures := len(spec.Choices) > 0 || spec.Usual != nil || spec.PastLimit != nil
		if err := validateCacheFigures(owner, spec.Choices, figures, spec.Source); err != nil {
			return err
		}
	}
	return nil
}

func validateCacheLifetime(owner string, lifetime *apiv3.CacheLifetime) error {
	if lifetime == nil {
		return nil
	}
	if !lifetime.Precision.Valid() {
		return fmt.Errorf("%s: invalid prompt_cache precision %q", owner, lifetime.Precision)
	}
	if lifetime.Minutes <= 0 {
		return fmt.Errorf("%s: prompt_cache minutes must be positive", owner)
	}
	if lifetime.ColdAfterMinutes == 0 {
		return nil
	}
	if lifetime.Precision != apiv3.CachePrecisionApproximate || lifetime.ColdAfterMinutes < lifetime.Minutes {
		return fmt.Errorf("%s: prompt_cache cold_after_minutes needs an approximate precision and at least minutes", owner)
	}
	return nil
}

func validateCacheFigures(owner string, choices []CacheWriteTTL, figures bool, source string) error {
	for _, choice := range choices {
		if choice != CacheWriteTTL5m && choice != CacheWriteTTL1h {
			return fmt.Errorf("%s: invalid prompt_cache choice %q", owner, choice)
		}
	}
	if source == "" {
		if figures {
			return fmt.Errorf("%s: prompt_cache figures require a source", owner)
		}
		return nil
	}
	if link, err := url.Parse(source); err != nil || link.Scheme != "https" || link.Host == "" {
		return fmt.Errorf("%s: prompt_cache source must be an https URL", owner)
	}
	return nil
}

func isValidAgentSlug(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		ch := s[i]
		isValid := (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '-'
		if !isValid {
			return false
		}
	}
	return true
}

func validateFamiliesFile(f catalogFamiliesFile) error {
	if f.SchemaVersion != CatalogSchemaVersion {
		return fmt.Errorf("unsupported schema_version %d (want %d)", f.SchemaVersion, CatalogSchemaVersion)
	}
	for rawKey, cw := range f.WindowSuffixes {
		key := strings.ToLower(strings.TrimSpace(rawKey))
		if key == "" {
			return fmt.Errorf("empty window_suffixes key")
		}
		spec := cw
		if err := validateContextWindowSpec("window_suffix "+key, &spec); err != nil {
			return err
		}
	}
	seenID := make(map[string]bool, len(f.Families))
	for _, fam := range f.Families {
		id := strings.TrimSpace(fam.ID)
		if id == "" {
			return fmt.Errorf("family entry missing id")
		}
		if seenID[id] {
			return fmt.Errorf("duplicate family id %q", id)
		}
		seenID[id] = true
		if fam.Disabled {
			continue
		}
		if strings.TrimSpace(fam.Prefix) == "" || strings.TrimSpace(fam.Provider) == "" {
			return fmt.Errorf("family %q: prefix and provider are required", id)
		}
		if err := validateContextWindowSpec("family "+id, fam.ContextWindow); err != nil {
			return err
		}
		if err := validatePricingSpec("family "+id, fam.DefaultPricing); err != nil {
			return err
		}
	}
	return nil
}

func validateModelsFile(f catalogModelsFile) error {
	if f.SchemaVersion != CatalogSchemaVersion {
		return fmt.Errorf("unsupported schema_version %d (want %d)", f.SchemaVersion, CatalogSchemaVersion)
	}
	for key, m := range f.Models {
		if err := validateModelEntry(key, m); err != nil {
			return err
		}
	}
	return nil
}

func validateModelEntry(key string, m ModelSpec) error {
	slug := strings.ToLower(strings.TrimSpace(key))
	if slug == "" {
		return fmt.Errorf("empty model key")
	}
	if m.Disabled {
		return nil
	}
	if strings.TrimSpace(m.Provider) == "" {
		return fmt.Errorf("model %q: missing provider", key)
	}
	if err := validateContextWindowSpec("model "+key, m.ContextWindow); err != nil {
		return err
	}
	return validatePricingSpec("model "+key, m.Pricing)
}

func validateContextWindowSpec(owner string, cw *ContextWindowSpec) error {
	if cw == nil {
		return nil
	}
	if cw.Tokens < 1 || cw.Tokens > MaxCatalogModelWindow {
		return fmt.Errorf("%s: context_window tokens %d outside [1, %d]", owner, cw.Tokens, MaxCatalogModelWindow)
	}
	if !cw.Reliability.Valid() {
		return fmt.Errorf("%s: invalid context_window reliability %q", owner, cw.Reliability)
	}
	return nil
}

func validatePricingSpec(owner string, p *ModelPricingSpec) error {
	if p == nil {
		return nil
	}
	if p.InputPerM < 0 || p.OutputPerM < 0 || p.CacheWrite5mRatio < 0 || p.CacheWrite1hRatio < 0 || p.CacheReadRatio < 0 {
		return fmt.Errorf("%s: pricing values must be non-negative", owner)
	}
	if p.DefaultCacheWriteTTL != "" && !p.DefaultCacheWriteTTL.Valid() {
		return fmt.Errorf("%s: invalid default_cache_write_ttl %q", owner, p.DefaultCacheWriteTTL)
	}
	prev := 0
	for _, tier := range p.PromptTiers {
		if tier.AboveTokens <= prev || tier.Multiplier < 0 {
			return fmt.Errorf("%s: invalid prompt_tier (above_tokens=%d multiplier=%v)", owner, tier.AboveTokens, tier.Multiplier)
		}
		prev = tier.AboveTokens
	}
	return nil
}

func compileAndValidateCatalog(b catalogRawBundle) (*ModelCatalog, error) {
	toolAliases, err := indexToolAliases(b.tools, b.providers)
	if err != nil {
		return nil, err
	}
	if err := validateFamilyRefs(b.families, b.providers); err != nil {
		return nil, err
	}
	modelAliases, err := indexModelAliases(b.models, b.providers, b.tools)
	if err != nil {
		return nil, err
	}
	ver, err := computeCatalogVersion(b)
	if err != nil {
		return nil, err
	}
	cat := &ModelCatalog{
		Version:           ver,
		PricingUpdated:    b.pricingUpdated,
		Providers:         b.providers,
		Tools:             b.tools,
		CanonicalPrefixes: b.canonicalPrefixes,
		WindowSuffixes:    b.windowSuffixes,
		Families:          b.families,
		Models:            b.models,
		toolAliases:       toolAliases,
		modelAliases:      modelAliases,
		defaultToolOrder:  buildDefaultToolOrder(b.tools),
		offerWhitelistSet: buildOfferWhitelistSet(b.providers),
	}
	cat.lookup = modellookup.NewIndex(cat.ToAPIV3())
	return cat, nil
}

func indexToolAliases(tools map[string]ToolSpec, providers map[string]ProviderSpec) (map[string]string, error) {
	aliases := make(map[string]string, len(tools)*2)
	keys := sortedMapKeys(tools)
	for _, toolKey := range keys {
		t := tools[toolKey]
		if prov := strings.ToLower(strings.TrimSpace(t.NativeProvider)); prov != "" {
			if _, ok := providers[prov]; !ok {
				return nil, fmt.Errorf("tool %q references unknown native_provider %q", toolKey, t.NativeProvider)
			}
		}
		if prev, exists := aliases[toolKey]; exists && prev != toolKey {
			return nil, fmt.Errorf("tool key %q collides with alias of %q", toolKey, prev)
		}
		aliases[toolKey] = toolKey
		for _, alias := range t.Aliases {
			a := strings.ToLower(strings.TrimSpace(alias))
			if a == "" {
				continue
			}
			if prev, exists := aliases[a]; exists && prev != toolKey {
				return nil, fmt.Errorf("duplicate tool alias %q on %q and %q", alias, prev, toolKey)
			}
			aliases[a] = toolKey
		}
	}
	return aliases, nil
}

func validateFamilyRefs(families []ModelFamilySpec, providers map[string]ProviderSpec) error {
	seen := make(map[string]bool, len(families))
	for _, fam := range families {
		if seen[fam.ID] {
			return fmt.Errorf("duplicate family id %q", fam.ID)
		}
		seen[fam.ID] = true
		prov := strings.ToLower(strings.TrimSpace(fam.Provider))
		if _, ok := providers[prov]; !ok {
			return fmt.Errorf("family %q references unknown provider %q", fam.ID, fam.Provider)
		}
		for scopeProv := range fam.QuotaScopes {
			if _, ok := providers[strings.ToLower(strings.TrimSpace(scopeProv))]; !ok {
				return fmt.Errorf("family %q quota_scopes references unknown provider %q", fam.ID, scopeProv)
			}
		}
	}
	return nil
}

func indexModelAliases(models map[string]ModelSpec, providers map[string]ProviderSpec, tools map[string]ToolSpec) (map[string]string, error) {
	aliases := make(map[string]string, len(models)*2)
	for _, modelID := range sortedMapKeys(models) {
		m := models[modelID]
		if _, ok := providers[strings.ToLower(strings.TrimSpace(m.Provider))]; !ok {
			return nil, fmt.Errorf("model %q references unknown provider %q", modelID, m.Provider)
		}
		for scopeProv := range m.QuotaScopes {
			if _, ok := providers[strings.ToLower(strings.TrimSpace(scopeProv))]; !ok {
				return nil, fmt.Errorf("model %q quota_scopes references unknown provider %q", modelID, scopeProv)
			}
		}
		for _, retiredTool := range m.RetiredInTools {
			rt := strings.ToLower(strings.TrimSpace(retiredTool))
			if _, ok := tools[rt]; !ok {
				return nil, fmt.Errorf("model %q retired_in_tools references unknown tool %q", modelID, retiredTool)
			}
		}
		if prev, exists := aliases[modelID]; exists && prev != modelID {
			return nil, fmt.Errorf("model key %q collides with alias of %q", modelID, prev)
		}
		aliases[modelID] = modelID
		for _, alias := range m.Aliases {
			a := strings.ToLower(strings.TrimSpace(alias))
			if a == "" {
				continue
			}
			if prev, exists := aliases[a]; exists && prev != modelID {
				return nil, fmt.Errorf("duplicate model alias %q on %q and %q", alias, prev, modelID)
			}
			aliases[a] = modelID
		}
	}
	return aliases, nil
}

func buildDefaultToolOrder(tools map[string]ToolSpec) []string {
	var ordered []string
	for key, t := range tools {
		if t.AutoOrder > 0 {
			ordered = append(ordered, key)
		}
	}
	sort.Slice(ordered, func(i, j int) bool {
		ai, aj := tools[ordered[i]].AutoOrder, tools[ordered[j]].AutoOrder
		if ai != aj {
			return ai < aj
		}
		return ordered[i] < ordered[j]
	})
	return ordered
}

func buildOfferWhitelistSet(providers map[string]ProviderSpec) map[string]map[string]bool {
	out := make(map[string]map[string]bool)
	for key, p := range providers {
		if p.OfferPolicy == nil || len(p.OfferPolicy.Whitelist) == 0 {
			continue
		}
		set := make(map[string]bool, len(p.OfferPolicy.Whitelist))
		for _, item := range p.OfferPolicy.Whitelist {
			if norm := strings.ToLower(strings.TrimSpace(item)); norm != "" {
				set[norm] = true
			}
		}
		out[key] = set
	}
	return out
}

func computeCatalogVersion(b catalogRawBundle) (string, error) {
	payload := struct {
		PricingUpdated    string                       `json:"pricing_updated"`
		Providers         map[string]ProviderSpec      `json:"providers"`
		Tools             map[string]ToolSpec          `json:"tools"`
		CanonicalPrefixes []string                     `json:"canonical_prefixes"`
		WindowSuffixes    map[string]ContextWindowSpec `json:"window_suffixes,omitempty"`
		Families          []ModelFamilySpec            `json:"families"`
		Models            map[string]ModelSpec         `json:"models"`
	}{
		PricingUpdated:    b.pricingUpdated,
		Providers:         b.providers,
		Tools:             b.tools,
		CanonicalPrefixes: b.canonicalPrefixes,
		WindowSuffixes:    b.windowSuffixes,
		Families:          b.families,
		Models:            b.models,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:16]), nil
}

func sortedMapKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
