package session

import (
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// Typed JSON contract of GET /api/v3/ui/usage. Every field mirrors the exact
// key, order and nullability the previous untyped response produced:
// nullable fields use pointers without omitempty (they serialize as null),
// and list fields are initialized non-nil so they serialize as [].

// uiUsageTotals is the "totals" object of the usage response.
type uiUsageTotals struct {
	Sessions          int                `json:"sessions"`
	Open              int                `json:"open"`
	Tokens            int64              `json:"tokens"`
	Requests          int64              `json:"requests"`
	RequestsMeasure   apiv3.MeasureState `json:"requests_measure"`
	Engines           map[string]int64   `json:"engines"`
	Input             int64              `json:"input"`
	Output            int64              `json:"output"`
	CacheRead         int64              `json:"cache_read"`
	CacheWrite        int64              `json:"cache_write"`
	CacheWriteMeasure apiv3.MeasureState `json:"cache_write_measure"`
}

// uiUsageSessionItem is one row of the "sessions" list (42 keys, key order preserved).
type uiUsageSessionItem struct {
	ID         int64    `json:"id"`
	Code       *string  `json:"code"`
	Role       *string  `json:"role"`
	Agent      string   `json:"agent"`
	AgentType  string   `json:"agent_type"`
	Tool       string   `json:"tool"`
	Machine    string   `json:"machine"`
	Repository string   `json:"repository"`
	Spaces     []string `json:"spaces"`
	AllSpaces  bool     `json:"all_spaces"`
	Model      *string  `json:"model"`
	Reasoning  *string  `json:"reasoning"`
	// Per-reasoning breakdown of the session usage in the window
	ByReasoning []domain.UsageReasoningSlice `json:"by_reasoning"`
	// Launch intelligence level (basic, standard, advanced, expert, max), falling back to the resolved session level
	Level         *domain.CognitiveLevel `json:"level"`
	Engine        string                 `json:"engine"`
	ToolAccountID *int64                 `json:"tool_account_id"`
	Provider      string                 `json:"provider"`
	AccountLabel  *string                `json:"account_label"`
	// Effective billing tier of the session's tool account, null without one
	BillingTier         *domain.BillingTier `json:"billing_tier"`
	QuotaSharePct       *float64            `json:"quota_share_pct"`
	QuotaErrorMarginPct *float64            `json:"quota_error_margin_pct,omitempty"`
	Messages            int64               `json:"messages"`
	MessagesTotal       int64               `json:"messages_total"`
	Launcher            *string             `json:"launcher"`
	ThreadID            *int64              `json:"thread_id"`
	ThreadSubject       *string             `json:"thread_subject"`
	Tokens              int64               `json:"tokens"`
	Input               int64               `json:"input"`
	Output              int64               `json:"output"`
	CacheRead           int64               `json:"cache_read"`
	CacheWrite          int64               `json:"cache_write"`
	CacheWriteMeasure   apiv3.MeasureState  `json:"cache_write_measure"`
	// Current context window usage of the session from session_metrics, when known
	ContextUsed *int `json:"context_used"`
	// Maximum context window size of the session from session_metrics, when known
	ContextMax      *int               `json:"context_max"`
	ContextNature   *string            `json:"context_nature"`
	Requests        int64              `json:"requests"`
	RequestsMeasure apiv3.MeasureState `json:"requests_measure"`
	Open            bool               `json:"open"`
	StartedAt       string             `json:"started_at"`
	EndedAt         *string            `json:"ended_at"`
	// [bar, input, output, cache read, cache write], the empty bars left out
	Bars             [][5]int64                     `json:"bars"`
	CacheEfficiency  *domain.SessionCacheEfficiency `json:"cache_efficiency"`
	EstimatedCostUSD *float64                       `json:"estimated_cost_usd"`
	Measures         *apiv3.UsageMeasureTotals      `json:"measures,omitempty"`
	Lineage          []apiv3.UsageLineageStep       `json:"lineage,omitempty"`
	LineageCount     *int                           `json:"lineage_count,omitempty"`
}

// uiUsageNamedGroup is one "repositories" or "launchers" entry.
type uiUsageNamedGroup struct {
	Name            string             `json:"name"`
	Sessions        int                `json:"sessions"`
	Tokens          int64              `json:"tokens"`
	Requests        int64              `json:"requests"`
	RequestsMeasure apiv3.MeasureState `json:"requests_measure"`
	Color           *int               `json:"color"`
}

// uiUsageThreadGroup is one "threads" entry.
type uiUsageThreadGroup struct {
	ID              int64              `json:"id"`
	Subject         string             `json:"subject"`
	Sessions        int                `json:"sessions"`
	Tokens          int64              `json:"tokens"`
	Requests        int64              `json:"requests"`
	RequestsMeasure apiv3.MeasureState `json:"requests_measure"`
	Color           *int               `json:"color"`
}

// uiUsageModelGroup is one "models" entry.
type uiUsageModelGroup struct {
	Name            string             `json:"name"`
	Reasoning       *string            `json:"reasoning"`
	Sessions        int                `json:"sessions"`
	Tokens          int64              `json:"tokens"`
	Requests        int64              `json:"requests"`
	RequestsMeasure apiv3.MeasureState `json:"requests_measure"`
	Color           *int               `json:"color"`
}

// uiUsageResponse is the top-level GET /api/v3/ui/usage payload (16 keys).
type uiUsageResponse struct {
	Totals          uiUsageTotals                       `json:"totals"`
	Sessions        []uiUsageSessionItem                `json:"sessions"`
	Repositories    []uiUsageNamedGroup                 `json:"repositories"`
	Threads         []uiUsageThreadGroup                `json:"threads"`
	Models          []uiUsageModelGroup                 `json:"models"`
	Launchers       []uiUsageNamedGroup                 `json:"launchers"`
	QuotaDeltas     map[string]domain.AccountQuotaDelta `json:"quota_deltas"`
	Now             string                              `json:"now"`
	Window          domain.UsageWindowName              `json:"window"`
	Since           string                              `json:"since"`
	Until           string                              `json:"until"`
	CustomRange     bool                                `json:"custom_range"`
	StepS           int                                 `json:"step_s"`
	BarCount        int                                 `json:"bar_count"`
	MeasuredSince   *string                             `json:"measured_since"`
	CacheEfficiency []domain.ToolCacheEfficiency        `json:"cache_efficiency"`
	Filter          *apiv3.UsageFilterState             `json:"filter,omitempty"`
	FilterOptions   *apiv3.UsageFilterOptions           `json:"filter_options,omitempty"`
	Headline        *apiv3.UsageHeadline                `json:"headline,omitempty"`
	Subscriptions   *apiv3.UsageSubscriptionsSummary    `json:"subscriptions,omitempty"`
	QuotaEstimates  []apiv3.UsagePaidQuotaEstimate      `json:"quota_estimates,omitempty"`
	Handoffs        *apiv3.UsageHandoffsSummary         `json:"handoffs,omitempty"`
	ContextCost     *apiv3.UsageContextCostSummary      `json:"context_cost,omitempty"`
	Rhythm          *apiv3.UsageRhythm                  `json:"rhythm,omitempty"`
	Compare         *apiv3.UsageCompare                 `json:"compare,omitempty"`
	// Unread names the parts that could not be read. The list of codes can grow:
	// ignore one you do not know.
	Unread []apiv3.UnreadPart `json:"unread,omitempty"`
}

// usageBillingTierPtr exposes a typed billing tier as a non-nil pointer, or nil when
// unset, so the JSON view omits the field's value instead of forcing "".
func usageBillingTierPtr(t domain.BillingTier) *domain.BillingTier {
	if t == "" {
		return nil
	}
	return &t
}

// usageStrPtr mirrors nullableString: an empty string serializes as null.
func usageStrPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// usageLevelPtr wraps a closed-list level slug as a typed pointer.
func usageLevelPtr(s string) *domain.CognitiveLevel {
	v := domain.CognitiveLevel(s)
	return &v
}

// usageTimeStrPtr mirrors nullableTime: a nil time serializes as null, otherwise
// the RFC3339Nano UTC timestamp.
func usageTimeStrPtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	v := t.UTC().Format(time.RFC3339Nano)
	return &v
}
