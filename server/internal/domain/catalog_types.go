package domain

// Unified model catalog value types and closed lists.

// CatalogSchemaVersion is the current schema version required in catalog JSON files.
const CatalogSchemaVersion = 1

// MaxCatalogModelWindow bounds positive context windows accepted by the catalog.
const MaxCatalogModelWindow = 100_000_000

// CatalogReliability classifies the provenance confidence of a model context window.
type CatalogReliability string

const (
	CatalogReliabilityOfficial CatalogReliability = "official"
	CatalogReliabilityObserved CatalogReliability = "observed"
	CatalogReliabilityAssumed  CatalogReliability = "assumed"
)

// AllCatalogReliabilities lists every valid CatalogReliability value.
func AllCatalogReliabilities() []CatalogReliability {
	return []CatalogReliability{
		CatalogReliabilityOfficial,
		CatalogReliabilityObserved,
		CatalogReliabilityAssumed,
	}
}

// Valid reports whether r belongs to the closed CatalogReliability list.
func (r CatalogReliability) Valid() bool { return inList(r, AllCatalogReliabilities()) }

// CacheWriteTTL identifies how cache creation tokens are billed when not split.
type CacheWriteTTL string

const (
	CacheWriteTTLNone CacheWriteTTL = "none"
	CacheWriteTTL5m   CacheWriteTTL = "5m"
	CacheWriteTTL1h   CacheWriteTTL = "1h"
)

// AllCacheWriteTTLs lists every valid CacheWriteTTL value.
func AllCacheWriteTTLs() []CacheWriteTTL {
	return []CacheWriteTTL{
		CacheWriteTTLNone,
		CacheWriteTTL5m,
		CacheWriteTTL1h,
	}
}

// Valid reports whether t belongs to the closed CacheWriteTTL list.
func (t CacheWriteTTL) Valid() bool { return inList(t, AllCacheWriteTTLs()) }

// PromptCacheSetter identifies who decides how long a prompt cache lives.
type PromptCacheSetter string

const (
	PromptCacheSetByClient   PromptCacheSetter = "client"
	PromptCacheSetByProvider PromptCacheSetter = "provider"
)

// AllPromptCacheSetters lists every valid PromptCacheSetter value.
func AllPromptCacheSetters() []PromptCacheSetter {
	return []PromptCacheSetter{
		PromptCacheSetByClient,
		PromptCacheSetByProvider,
	}
}

// Valid reports whether s belongs to the closed PromptCacheSetter list.
func (s PromptCacheSetter) Valid() bool { return inList(s, AllPromptCacheSetters()) }

// PromptCacheSpec declares how a tool's prompt cache expires. It informs
// screens and takes no part in cost estimates. A zero field means unknown.
type PromptCacheSpec struct {
	SetBy           PromptCacheSetter `json:"set_by,omitempty"`
	Choices         []CacheWriteTTL   `json:"choices,omitempty"`
	LifetimeMinutes int               `json:"lifetime_minutes,omitempty"`
	Source          string            `json:"source,omitempty"`
}

// OfferPolicyMode defines how a provider filters host-offered model identifiers.
type OfferPolicyMode string

const (
	OfferPolicyAny                   OfferPolicyMode = "any"
	OfferPolicyFreeSuffixOrRouter    OfferPolicyMode = "free_suffix_or_router"
	OfferPolicyWhitelist             OfferPolicyMode = "whitelist"
	OfferPolicyRequireProviderPrefix OfferPolicyMode = "require_provider_prefix"
	OfferPolicyRequireEndpointPrefix OfferPolicyMode = "require_endpoint_prefix"
)

// AllOfferPolicyModes lists every valid OfferPolicyMode value.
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
func (m OfferPolicyMode) Valid() bool { return inList(m, AllOfferPolicyModes()) }

// MetricNature identifies whether a tool reports fill-level or cumulative context tokens.
type MetricNature string

const (
	MetricNatureFill       MetricNature = "fill"
	MetricNatureCumulative MetricNature = "cumulative"
)

// AllMetricNatures lists every valid MetricNature value.
func AllMetricNatures() []MetricNature {
	return []MetricNature{
		MetricNatureFill,
		MetricNatureCumulative,
	}
}

// Valid reports whether n belongs to the closed MetricNature list.
func (n MetricNature) Valid() bool { return inList(n, AllMetricNatures()) }

// MaxGuardPolicy controls how GuardModelRank treats unlisted models of a provider.
type MaxGuardPolicy string

const (
	MaxGuardNormal     MaxGuardPolicy = "normal"
	MaxGuardFailClosed MaxGuardPolicy = "fail_closed_max"
)

// AllMaxGuardPolicies lists every valid MaxGuardPolicy value.
func AllMaxGuardPolicies() []MaxGuardPolicy {
	return []MaxGuardPolicy{
		MaxGuardNormal,
		MaxGuardFailClosed,
	}
}

// Valid reports whether p belongs to the closed MaxGuardPolicy list.
func (p MaxGuardPolicy) Valid() bool { return inList(p, AllMaxGuardPolicies()) }

// CatalogQuotaWindow defines a provider's primary quota window and default uncertainty.
type CatalogQuotaWindow struct {
	Window                string `json:"window"`
	Scope                 string `json:"scope,omitempty"`
	DefaultUncertaintyPct int    `json:"default_uncertainty_pct"`
}

// CatalogOfferPolicy declares the host-offer acceptance rule for a provider.
type CatalogOfferPolicy struct {
	Mode           OfferPolicyMode `json:"mode"`
	RequiredPrefix string          `json:"required_prefix,omitempty"`
	FreeSuffix     string          `json:"free_suffix,omitempty"`
	FreeRouter     string          `json:"free_router,omitempty"`
	Whitelist      []string        `json:"whitelist,omitempty"`
}

// ProviderSpec holds metadata and policies owned by an AI provider.
type ProviderSpec struct {
	DisplayName   string  `json:"display_name"`
	CautionFactor float64 `json:"caution_factor,omitempty"`
	// QuotaReadIntervalS sets the provider's polling cadence in seconds.
	// OpenRouter uses 300 s because its only window is the UTC day's
	// free-request counter, which an agent session can move by dozens between
	// two readings (leaving a 15-minute default visibly frozen, while the 5h
	// fast path never triggers on a "day" window), and the connector caches
	// its key reading for 5 minutes so 300 s is the finest useful cadence.
	QuotaReadIntervalS     int                 `json:"quota_read_interval_s,omitempty"`
	QuotaReadFastIntervalS int                 `json:"quota_read_fast_interval_s,omitempty"`
	PrimaryQuotaWindow     *CatalogQuotaWindow `json:"primary_quota_window,omitempty"`
	ScopeOrder             []string            `json:"scope_order,omitempty"`
	DefaultScope           string              `json:"default_scope,omitempty"`
	MaxGuardPolicy         MaxGuardPolicy      `json:"max_guard_policy,omitempty"`
	MaxGuardPrefixes       []string            `json:"max_guard_prefixes,omitempty"`
	MaxGuardVendorTokens   []string            `json:"max_guard_vendor_tokens,omitempty"`
	BelowMaxFamilies       []string            `json:"below_max_families,omitempty"`
	OfferPolicy            *CatalogOfferPolicy `json:"offer_policy,omitempty"`
	Disabled               bool                `json:"disabled,omitempty"`
}

// ToolSpec holds metadata and server-side defaults owned by a CLI or IDE tool.
type ToolSpec struct {
	DisplayName               string           `json:"display_name"`
	Family                    string           `json:"family,omitempty"`
	AgentSlug                 *string          `json:"agent_slug,omitempty"`
	Icon                      string           `json:"icon,omitempty"`
	Engine                    string           `json:"engine,omitempty"`
	NativeProvider            string           `json:"native_provider,omitempty"`
	Aliases                   []string         `json:"aliases,omitempty"`
	MultiProvider             bool             `json:"multi_provider,omitempty"`
	AutoOrder                 int              `json:"auto_order,omitempty"`
	Connectable               bool             `json:"connectable,omitempty"`
	AutoRead                  bool             `json:"auto_read,omitempty"`
	DefaultMetricNature       MetricNature     `json:"default_metric_nature,omitempty"`
	DefaultCacheWriteTTL      CacheWriteTTL    `json:"default_cache_write_ttl,omitempty"`
	PromptCache               *PromptCacheSpec `json:"prompt_cache,omitempty"`
	SupportsWorktreeIsolation bool             `json:"supports_worktree_isolation,omitempty"`
	AcceptedEfforts           []string         `json:"accepted_efforts,omitempty"`
	AcceptsAnyEffort          bool             `json:"accepts_any_effort,omitempty"`
	ReconnectHosts            []string         `json:"reconnect_hosts,omitempty"`
	FallbackModels            []string         `json:"fallback_models,omitempty"`
	DefaultModel              string           `json:"default_model,omitempty"`
	Disabled                  bool             `json:"disabled,omitempty"`
}

// ContextWindowSpec holds a model or family context window and its provenance.
type ContextWindowSpec struct {
	Tokens      int                `json:"tokens"`
	Reliability CatalogReliability `json:"reliability"`
	Source      string             `json:"source,omitempty"`
}

// PromptTierSpec defines a prompt-size multiplier threshold above a token count.
type PromptTierSpec struct {
	AboveTokens int     `json:"above_tokens"`
	Multiplier  float64 `json:"multiplier"`
}

// ModelPricingSpec holds per-million USD prices, cache ratios, and prompt-size tiers.
type ModelPricingSpec struct {
	InputPerM            float64          `json:"input_per_m"`
	OutputPerM           float64          `json:"output_per_m"`
	CacheWrite5mRatio    float64          `json:"cache_write_5m_ratio"`
	CacheWrite1hRatio    float64          `json:"cache_write_1h_ratio"`
	CacheReadRatio       float64          `json:"cache_read_ratio"`
	DefaultCacheWriteTTL CacheWriteTTL    `json:"default_cache_write_ttl,omitempty"`
	PromptTiers          []PromptTierSpec `json:"prompt_tiers,omitempty"`
}

// ModelFamilySpec defines ordered prefix-based fallback metadata for a model family.
type ModelFamilySpec struct {
	ID                string             `json:"id"`
	Prefix            string             `json:"prefix"`
	ExcludeSubstrings []string           `json:"exclude_substrings,omitempty"`
	Provider          string             `json:"provider"`
	QuotaScopes       map[string]string  `json:"quota_scopes,omitempty"`
	ContextWindow     *ContextWindowSpec `json:"context_window,omitempty"`
	DefaultPricing    *ModelPricingSpec  `json:"default_pricing,omitempty"`
	Disabled          bool               `json:"disabled,omitempty"`
}

// ModelSpec defines canonical metadata, window, and pricing for a concrete model ID.
type ModelSpec struct {
	Provider       string             `json:"provider"`
	Family         string             `json:"family,omitempty"`
	DisplayName    string             `json:"display_name,omitempty"`
	Aliases        []string           `json:"aliases,omitempty"`
	QuotaScopes    map[string]string  `json:"quota_scopes,omitempty"`
	RetiredInTools []string           `json:"retired_in_tools,omitempty"`
	ContextWindow  *ContextWindowSpec `json:"context_window,omitempty"`
	Pricing        *ModelPricingSpec  `json:"pricing,omitempty"`
	Disabled       bool               `json:"disabled,omitempty"`
}

// ModelCatalog is an immutable compiled snapshot of shipped defaults merged
// with optional instance overrides.
type ModelCatalog struct {
	Version           string
	PricingUpdated    string
	Providers         map[string]ProviderSpec
	Tools             map[string]ToolSpec
	CanonicalPrefixes []string
	WindowSuffixes    map[string]ContextWindowSpec
	Families          []ModelFamilySpec
	Models            map[string]ModelSpec

	toolAliases       map[string]string
	modelAliases      map[string]string
	defaultToolOrder  []string
	offerWhitelistSet map[string]map[string]bool
	windowSuffixOrder []string
}
