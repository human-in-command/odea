package domain

import "odea/shared/modellookup"

const CatalogSchemaVersion = 1

const MaxCatalogModelWindow = 100_000_000

type CatalogReliability string

const (
	CatalogReliabilityOfficial CatalogReliability = "official"
	CatalogReliabilityObserved CatalogReliability = "observed"
	CatalogReliabilityAssumed  CatalogReliability = "assumed"
)

func AllCatalogReliabilities() []CatalogReliability {
	return []CatalogReliability{
		CatalogReliabilityOfficial,
		CatalogReliabilityObserved,
		CatalogReliabilityAssumed,
	}
}

func (r CatalogReliability) Valid() bool { return inList(r, AllCatalogReliabilities()) }

type CacheWriteTTL string

const (
	CacheWriteTTLNone CacheWriteTTL = "none"
	CacheWriteTTL5m   CacheWriteTTL = "5m"
	CacheWriteTTL1h   CacheWriteTTL = "1h"
)

func AllCacheWriteTTLs() []CacheWriteTTL {
	return []CacheWriteTTL{
		CacheWriteTTLNone,
		CacheWriteTTL5m,
		CacheWriteTTL1h,
	}
}

func (t CacheWriteTTL) Valid() bool { return inList(t, AllCacheWriteTTLs()) }

type PromptCacheSetter string

const (
	PromptCacheSetByClient   PromptCacheSetter = "client"
	PromptCacheSetByProvider PromptCacheSetter = "provider"
)

func AllPromptCacheSetters() []PromptCacheSetter {
	return []PromptCacheSetter{
		PromptCacheSetByClient,
		PromptCacheSetByProvider,
	}
}

func (s PromptCacheSetter) Valid() bool { return inList(s, AllPromptCacheSetters()) }

type PromptCacheSpec struct {
	Choices []CacheWriteTTL `json:"choices,omitempty"`
	Source  string          `json:"source,omitempty"`
}

type OfferPolicyMode string

const (
	OfferPolicyAny                   OfferPolicyMode = "any"
	OfferPolicyFreeSuffixOrRouter    OfferPolicyMode = "free_suffix_or_router"
	OfferPolicyWhitelist             OfferPolicyMode = "whitelist"
	OfferPolicyRequireProviderPrefix OfferPolicyMode = "require_provider_prefix"
	OfferPolicyRequireEndpointPrefix OfferPolicyMode = "require_endpoint_prefix"
)

func AllOfferPolicyModes() []OfferPolicyMode {
	return []OfferPolicyMode{
		OfferPolicyAny,
		OfferPolicyFreeSuffixOrRouter,
		OfferPolicyWhitelist,
		OfferPolicyRequireProviderPrefix,
		OfferPolicyRequireEndpointPrefix,
	}
}

func (m OfferPolicyMode) Valid() bool { return inList(m, AllOfferPolicyModes()) }

type MetricNature string

const (
	MetricNatureFill       MetricNature = "fill"
	MetricNatureCumulative MetricNature = "cumulative"
)

func AllMetricNatures() []MetricNature {
	return []MetricNature{
		MetricNatureFill,
		MetricNatureCumulative,
	}
}

func (n MetricNature) Valid() bool { return inList(n, AllMetricNatures()) }

type MaxGuardPolicy string

const (
	MaxGuardNormal     MaxGuardPolicy = "normal"
	MaxGuardFailClosed MaxGuardPolicy = "fail_closed_max"
)

func AllMaxGuardPolicies() []MaxGuardPolicy {
	return []MaxGuardPolicy{
		MaxGuardNormal,
		MaxGuardFailClosed,
	}
}

func (p MaxGuardPolicy) Valid() bool { return inList(p, AllMaxGuardPolicies()) }

type CatalogQuotaWindow struct {
	Window                string `json:"window"`
	Scope                 string `json:"scope,omitempty"`
	DefaultUncertaintyPct int    `json:"default_uncertainty_pct"`
}

type CatalogOfferPolicy struct {
	Mode           OfferPolicyMode `json:"mode"`
	RequiredPrefix string          `json:"required_prefix,omitempty"`
	FreeSuffix     string          `json:"free_suffix,omitempty"`
	FreeRouter     string          `json:"free_router,omitempty"`
	Whitelist      []string        `json:"whitelist,omitempty"`
}

type ProviderSpec struct {
	DisplayName   string       `json:"display_name"`
	AccessModes   []AccessMode `json:"access_modes,omitempty"`
	CautionFactor float64      `json:"caution_factor,omitempty"`
	// OpenRouter uses 300 s: its only window is the UTC day's free-request counter, which can move by dozens between readings.
	// A 15-minute default would look visibly frozen, and the 5h fast path never triggers on a day window.
	// The connector caches its key reading for 5 minutes, so 300 s is the finest useful cadence.
	QuotaReadIntervalS     int                 `json:"quota_read_interval_s,omitempty"`
	QuotaReadFastIntervalS int                 `json:"quota_read_fast_interval_s,omitempty"`
	PrimaryQuotaWindow     *CatalogQuotaWindow `json:"primary_quota_window,omitempty"`
	ScopeOrder             []string            `json:"scope_order,omitempty"`
	DefaultScope           string              `json:"default_scope,omitempty"`
	IndependentQuotaPools  []string            `json:"independent_quota_pools,omitempty"`
	MaxGuardPolicy         MaxGuardPolicy      `json:"max_guard_policy,omitempty"`
	MaxGuardPrefixes       []string            `json:"max_guard_prefixes,omitempty"`
	MaxGuardVendorTokens   []string            `json:"max_guard_vendor_tokens,omitempty"`
	BelowMaxFamilies       []string            `json:"below_max_families,omitempty"`
	OfferPolicy            *CatalogOfferPolicy `json:"offer_policy,omitempty"`
	Disabled               bool                `json:"disabled,omitempty"`

	PromptCache map[ToolAccountType]ProviderCacheSpec `json:"prompt_cache,omitempty"`
}

type ToolSpec struct {
	DisplayName               string           `json:"display_name"`
	Family                    string           `json:"family,omitempty"`
	AgentSlug                 *string          `json:"agent_slug,omitempty"`
	Icon                      string           `json:"icon,omitempty"`
	Engine                    string           `json:"engine,omitempty"`
	NativeProvider            string           `json:"native_provider,omitempty"`
	Account                   string           `json:"account,omitempty"`
	Aliases                   []string         `json:"aliases,omitempty"`
	MultiProvider             bool             `json:"multi_provider,omitempty"`
	RequiresKnownModel        bool             `json:"requires_known_model,omitempty"`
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

type ContextWindowSpec struct {
	Tokens      int                `json:"tokens"`
	Reliability CatalogReliability `json:"reliability"`
	Source      string             `json:"source,omitempty"`
}

type PromptTierSpec struct {
	AboveTokens int     `json:"above_tokens"`
	Multiplier  float64 `json:"multiplier"`
}

type ModelPricingSpec struct {
	InputPerM            float64          `json:"input_per_m"`
	OutputPerM           float64          `json:"output_per_m"`
	CacheWrite5mRatio    float64          `json:"cache_write_5m_ratio"`
	CacheWrite1hRatio    float64          `json:"cache_write_1h_ratio"`
	CacheReadRatio       float64          `json:"cache_read_ratio"`
	DefaultCacheWriteTTL CacheWriteTTL    `json:"default_cache_write_ttl,omitempty"`
	PromptTiers          []PromptTierSpec `json:"prompt_tiers,omitempty"`
}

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
	lookup            *modellookup.Index
}
