package apiv3

// CatalogReliability classifies the provenance confidence of a model context window.
type CatalogReliability string

// Catalog context-window reliability levels.
const (
	CatalogReliabilityOfficial CatalogReliability = "official"
	CatalogReliabilityObserved CatalogReliability = "observed"
	CatalogReliabilityAssumed  CatalogReliability = "assumed"
)

// AllCatalogReliabilities returns every CatalogReliability value.
func AllCatalogReliabilities() []CatalogReliability {
	return []CatalogReliability{
		CatalogReliabilityOfficial,
		CatalogReliabilityObserved,
		CatalogReliabilityAssumed,
	}
}

// Valid reports whether r belongs to the closed CatalogReliability list.
func (r CatalogReliability) Valid() bool {
	switch r {
	case CatalogReliabilityOfficial, CatalogReliabilityObserved, CatalogReliabilityAssumed:
		return true
	default:
		return false
	}
}

// MetricNature identifies whether a tool reports fill-level or cumulative context tokens.
type MetricNature string

// Metric natures.
const (
	MetricNatureFill       MetricNature = "fill"
	MetricNatureCumulative MetricNature = "cumulative"
)

// AllMetricNatures returns every MetricNature value.
func AllMetricNatures() []MetricNature {
	return []MetricNature{
		MetricNatureFill,
		MetricNatureCumulative,
	}
}

// Valid reports whether n belongs to the closed MetricNature list.
func (n MetricNature) Valid() bool {
	switch n {
	case MetricNatureFill, MetricNatureCumulative:
		return true
	default:
		return false
	}
}

// PromptCacheSetter identifies who decides how long a prompt cache lives.
type PromptCacheSetter string

// Prompt cache setters.
const (
	PromptCacheSetByClient   PromptCacheSetter = "client"
	PromptCacheSetByProvider PromptCacheSetter = "provider"
)

// AllPromptCacheSetters returns every PromptCacheSetter value.
func AllPromptCacheSetters() []PromptCacheSetter {
	return []PromptCacheSetter{
		PromptCacheSetByClient,
		PromptCacheSetByProvider,
	}
}

// Valid reports whether s belongs to the closed PromptCacheSetter list.
func (s PromptCacheSetter) Valid() bool {
	switch s {
	case PromptCacheSetByClient, PromptCacheSetByProvider:
		return true
	default:
		return false
	}
}

// PromptCacheChoice is a cache lifetime a client can request.
type PromptCacheChoice string

// Prompt cache choices.
const (
	PromptCacheChoice5m PromptCacheChoice = "5m"
	PromptCacheChoice1h PromptCacheChoice = "1h"
)

// AllPromptCacheChoices returns every PromptCacheChoice value.
func AllPromptCacheChoices() []PromptCacheChoice {
	return []PromptCacheChoice{
		PromptCacheChoice5m,
		PromptCacheChoice1h,
	}
}

// Valid reports whether c belongs to the closed PromptCacheChoice list.
func (c PromptCacheChoice) Valid() bool {
	switch c {
	case PromptCacheChoice5m, PromptCacheChoice1h:
		return true
	default:
		return false
	}
}

// CatalogPromptCache lists the cache lifetimes a tool can request.
type CatalogPromptCache struct {
	Choices []PromptCacheChoice `json:"choices,omitempty"`
	Source  string              `json:"source,omitempty"`
}

// OfferPolicyMode defines how a provider filters host-offered model identifiers.
type OfferPolicyMode string

// Offer policy modes.
const (
	OfferPolicyAny                   OfferPolicyMode = "any"
	OfferPolicyFreeSuffixOrRouter    OfferPolicyMode = "free_suffix_or_router"
	OfferPolicyWhitelist             OfferPolicyMode = "whitelist"
	OfferPolicyRequireProviderPrefix OfferPolicyMode = "require_provider_prefix"
	OfferPolicyRequireEndpointPrefix OfferPolicyMode = "require_endpoint_prefix"
)

// AllOfferPolicyModes returns every OfferPolicyMode value.
func AllOfferPolicyModes() []OfferPolicyMode {
	return []OfferPolicyMode{
		OfferPolicyAny,
		OfferPolicyFreeSuffixOrRouter,
		OfferPolicyWhitelist,
		OfferPolicyRequireProviderPrefix,
		OfferPolicyRequireEndpointPrefix,
	}
}

// Valid reports whether m belongs to the closed OfferPolicyMode list.
func (m OfferPolicyMode) Valid() bool {
	switch m {
	case OfferPolicyAny,
		OfferPolicyFreeSuffixOrRouter,
		OfferPolicyWhitelist,
		OfferPolicyRequireProviderPrefix,
		OfferPolicyRequireEndpointPrefix:
		return true
	default:
		return false
	}
}

// EffortLevel is a reasoning effort slug accepted by a tool.
type EffortLevel string

// Effort levels.
const (
	EffortLevelLow    EffortLevel = "low"
	EffortLevelMedium EffortLevel = "medium"
	EffortLevelHigh   EffortLevel = "high"
	EffortLevelXHigh  EffortLevel = "xhigh"
	EffortLevelMax    EffortLevel = "max"
)

// AllEffortLevels returns every EffortLevel value.
func AllEffortLevels() []EffortLevel {
	return []EffortLevel{
		EffortLevelLow,
		EffortLevelMedium,
		EffortLevelHigh,
		EffortLevelXHigh,
		EffortLevelMax,
	}
}

// Valid reports whether e belongs to the closed EffortLevel list.
func (e EffortLevel) Valid() bool {
	switch e {
	case EffortLevelLow, EffortLevelMedium, EffortLevelHigh, EffortLevelXHigh, EffortLevelMax:
		return true
	default:
		return false
	}
}

// CatalogContextWindow describes a model, family, or suffix context window.
type CatalogContextWindow struct {
	Tokens      int                `json:"tokens"`
	Reliability CatalogReliability `json:"reliability"`
	Source      string             `json:"source,omitempty"`
}

// CatalogOfferPolicy declares how a provider filters host-offered model IDs.
type CatalogOfferPolicy struct {
	Mode           OfferPolicyMode `json:"mode"`
	RequiredPrefix string          `json:"required_prefix,omitempty"`
	FreeSuffix     string          `json:"free_suffix,omitempty"`
	FreeRouter     string          `json:"free_router,omitempty"`
	Whitelist      []string        `json:"whitelist,omitempty"`
}

// CatalogProvider holds the screen- and connector-facing metadata of a provider.
type CatalogProvider struct {
	DisplayName  string                                   `json:"display_name"`
	ScopeOrder   []string                                 `json:"scope_order,omitempty"`
	DefaultScope string                                   `json:"default_scope,omitempty"`
	OfferPolicy  *CatalogOfferPolicy                      `json:"offer_policy,omitempty"`
	PromptCache  map[ToolAccountType]CatalogProviderCache `json:"prompt_cache,omitempty"`
	CacheRatios  *CatalogCacheRatios                      `json:"cache_ratios,omitempty"`
	AccessModes  []AccessMode                             `json:"access_modes,omitempty"`
}

// CatalogTool holds the screen- and connector-facing metadata of a coding tool.
type CatalogTool struct {
	DisplayName               string              `json:"display_name"`
	Family                    string              `json:"family,omitempty"`
	Icon                      string              `json:"icon,omitempty"`
	Engine                    string              `json:"engine,omitempty"`
	NativeProvider            string              `json:"native_provider,omitempty"`
	Account                   string              `json:"account,omitempty"`
	Aliases                   []string            `json:"aliases,omitempty"`
	MultiProvider             bool                `json:"multi_provider,omitempty"`
	AutoOrder                 int                 `json:"auto_order,omitempty"`
	Connectable               bool                `json:"connectable,omitempty"`
	AutoRead                  bool                `json:"auto_read,omitempty"`
	DefaultMetricNature       MetricNature        `json:"default_metric_nature,omitempty"`
	SupportsWorktreeIsolation bool                `json:"supports_worktree_isolation,omitempty"`
	AcceptedEfforts           []EffortLevel       `json:"accepted_efforts,omitempty"`
	AcceptsAnyEffort          bool                `json:"accepts_any_effort,omitempty"`
	FallbackModels            []string            `json:"fallback_models,omitempty"`
	DefaultModel              string              `json:"default_model,omitempty"`
	PromptCache               *CatalogPromptCache `json:"prompt_cache,omitempty"`
}

// CatalogModelFamily holds prefix-matched fallback metadata for a model family.
type CatalogModelFamily struct {
	ID                string                `json:"id"`
	Prefix            string                `json:"prefix"`
	ExcludeSubstrings []string              `json:"exclude_substrings,omitempty"`
	Provider          string                `json:"provider"`
	QuotaScopes       map[string]string     `json:"quota_scopes,omitempty"`
	ContextWindow     *CatalogContextWindow `json:"context_window,omitempty"`
}

// CatalogModel holds canonical metadata for a concrete model identifier.
type CatalogModel struct {
	Provider       string                `json:"provider"`
	Family         string                `json:"family,omitempty"`
	DisplayName    string                `json:"display_name,omitempty"`
	Aliases        []string              `json:"aliases,omitempty"`
	QuotaScopes    map[string]string     `json:"quota_scopes,omitempty"`
	RetiredInTools []string              `json:"retired_in_tools,omitempty"`
	ContextWindow  *CatalogContextWindow `json:"context_window,omitempty"`
}

// ModelCatalogResponse is the read-only catalog projection returned by
// GET /api/v3/ui/catalog and GET /api/v3/connector/catalog.
type ModelCatalogResponse struct {
	Version           string                          `json:"version"`
	CanonicalPrefixes []string                        `json:"canonical_prefixes,omitempty"`
	WindowSuffixes    map[string]CatalogContextWindow `json:"window_suffixes"`
	Providers         map[string]CatalogProvider      `json:"providers"`
	Tools             map[string]CatalogTool          `json:"tools"`
	Families          []CatalogModelFamily            `json:"families"`
	Models            map[string]CatalogModel         `json:"models"`
}
