package apiv3

// UsageMeasureTotals carries the five canonical usage measures plus total input
// (`input + cache_write` when both are reported). Unknown measures serialize as
// `null` (never `0`); when a sum mixes reported and unreported sources, the
// known sum is preserved and the matching `*_partial` flag is true.
type UsageMeasureTotals struct {
	Calls             *int64 `json:"calls"`
	CallsPartial      bool   `json:"calls_partial"`
	Input             *int64 `json:"input"`
	InputPartial      bool   `json:"input_partial"`
	CacheWrite        *int64 `json:"cache_write"`
	CacheWritePartial bool   `json:"cache_write_partial"`
	CacheRead         *int64 `json:"cache_read"`
	CacheReadPartial  bool   `json:"cache_read_partial"`
	Output            *int64 `json:"output"`
	OutputPartial     bool   `json:"output_partial"`
	TotalInput        *int64 `json:"total_input"`
	TotalInputPartial bool   `json:"total_input_partial"`
}

// UsageMeasureMedians holds, for each of the five measures, the median of the
// intervals that have at least one call, among those where the measure is
// known. Idle intervals are skipped, an active interval with a measured 0 counts
// as 0, an active interval whose measure is unknown is ignored, and the value is
// `null` when no interval is retained.
type UsageMeasureMedians struct {
	Calls      *float64 `json:"calls"`
	Input      *float64 `json:"input"`
	CacheWrite *float64 `json:"cache_write"`
	CacheRead  *float64 `json:"cache_read"`
	Output     *float64 `json:"output"`
}

// UsageFilterState echoes the active query filters applied to rhythm, compare,
// and sessions. BillingTier is null when all billing tiers are included.
type UsageFilterState struct {
	Window        UsageWindowName `json:"window"`
	From          string          `json:"from"`
	To            string          `json:"to"`
	SliceFrom     *string         `json:"slice_from"`
	SliceTo       *string         `json:"slice_to"`
	BillingTier   *BillingTier    `json:"billing_tier"`
	ToolAccountID *int64          `json:"tool_account_id"`
	Project       *string         `json:"project"`
	Tool          *string         `json:"tool"`
	Level         *CognitiveLevel `json:"level"`
	Metric        UsageMetric     `json:"metric"`
	GroupBy       UsageGroupBy    `json:"group_by"`
}

// UsageFilterAccountOption is one selectable tool account option in the Usage
// screen filter bar.
type UsageFilterAccountOption struct {
	ID    int64  `json:"id"`
	Label string `json:"label"`
}

// UsageFilterOptions carries the full selectable facet values available on the
// pre-facet usage window for the caller, so active filters never hide sibling options.
type UsageFilterOptions struct {
	Accounts []UsageFilterAccountOption `json:"accounts"`
	Projects []string                   `json:"projects"`
	Tools    []string                   `json:"tools"`
}

// UsageHeadline carries the closed-list 24-hour overview verdict derived from
// ForecastQuota / ForecastMonth along with its raw factual counters.
type UsageHeadline struct {
	Case                UsageHeadlineCase  `json:"case"`
	Since               string             `json:"since"`
	Until               string             `json:"until"`
	PrimaryAccountID    *int64             `json:"primary_account_id"`
	PrimaryAccountLabel *string            `json:"primary_account_label"`
	PrimaryScope        *string            `json:"primary_scope"`
	PrimaryWindow       *string            `json:"primary_window"`
	ResetsAt            *string            `json:"resets_at"`
	FullAt              *string            `json:"full_at"`
	AffectedCount       int                `json:"affected_count"`
	Sessions            int                `json:"sessions"`
	Measures            UsageMeasureTotals `json:"measures"`
	PaidCalls           *int64             `json:"paid_calls"`
	PaidCallsPartial    bool               `json:"paid_calls_partial"`
	FreeCalls           *int64             `json:"free_calls"`
	FreeCallsPartial    bool               `json:"free_calls_partial"`
	LocalCalls          *int64             `json:"local_calls"`
	LocalCallsPartial   bool               `json:"local_calls_partial"`
	PaidSharePct        *float64           `json:"paid_share_pct"`
	FreeSharePct        *float64           `json:"free_share_pct"`
	LocalSharePct       *float64           `json:"local_share_pct"`
	HandoffsSucceeded   *int               `json:"handoffs_succeeded"`
	HandoffsTotal       *int               `json:"handoffs_total"`
	WakesCount          *int               `json:"wakes_count"`
}

// UsagePaidQuotaReserve describes the volume consumed on a paid quota reserve
// (the running cycle, or the previous completed cycle right after a reset).
// Unknown measures serialize as null (never 0).
type UsagePaidQuotaReserve struct {
	Tokens        *int64       `json:"tokens"`
	Calls         *int64       `json:"calls"`
	CallsMeasure  MeasureState `json:"calls_measure"`
	ConsumedPct   *float64     `json:"consumed_pct"`
	PreviousCycle bool         `json:"previous_cycle"`
}

// UsagePaidQuotaWindow describes one paid subscription quota window for the
// "What will run out, and when" block. RecentPace, UsualPace, and Reserve are
// null when unknown or unmeasured (never 0 for missing data).
type UsagePaidQuotaWindow struct {
	ToolAccountID  int64                  `json:"tool_account_id"`
	AccountLabel   string                 `json:"account_label"`
	Provider       string                 `json:"provider"`
	Scope          string                 `json:"scope"`
	Window         string                 `json:"window"`
	Utilization    *float64               `json:"utilization"`
	Verdict        QuotaForecastVerdict   `json:"verdict"`
	ElapsedPct     *float64               `json:"elapsed_pct"`
	ResetsAt       *string                `json:"resets_at"`
	FullAt         *string                `json:"full_at"`
	FullEarliest   *string                `json:"full_earliest"`
	FullLatest     *string                `json:"full_latest"`
	RecentPace     *float64               `json:"recent_pace"`
	UsualPace      *float64               `json:"usual_pace"`
	Reserve        *UsagePaidQuotaReserve `json:"reserve"`
	MeasureCount   *int                   `json:"measure_count,omitempty"`
	CacheDurationS *int64                 `json:"cache_duration_s"`
}

// UsagePaidQuotaEstimate compares a paid subscription's session-attributed
// estimated quota share against the provider's own gauge (quota_history) over
// the queried range, with an empirical error margin and measure counts.
// Null values replace optimistic zeros whenever gauge or session measures are
// missing; unpriced and unsplit shares are exposed without guessed weights.
type UsagePaidQuotaEstimate struct {
	ToolAccountID     int64              `json:"tool_account_id"`
	AccountLabel      string             `json:"account_label"`
	Provider          string             `json:"provider"`
	Scope             string             `json:"scope,omitempty"`
	Window            string             `json:"window"`
	Status            QuotaEstimateState `json:"status"`
	GaugeDeltaPct     *float64           `json:"gauge_delta_pct"`
	EstimatedSharePct *float64           `json:"estimated_share_pct"`
	ErrorMarginPct    *float64           `json:"error_margin_pct"`
	GaugeStepPct      *float64           `json:"gauge_step_pct"`
	MeasureCount      int                `json:"measure_count"`
	GaugeReadings     int                `json:"gauge_readings"`
	SessionMeasures   int                `json:"session_measures"`
	UnpricedShare     float64            `json:"unpriced_share"`
	UnsplitShare      float64            `json:"unsplit_share"`
}

// UsageAccountActivity summarizes one free or local account, even at zero calls
// over the last 24 hours, including its trailing 7-day activity.
type UsageAccountActivity struct {
	ToolAccountID   int64        `json:"tool_account_id"`
	AccountLabel    string       `json:"account_label"`
	Provider        string       `json:"provider"`
	BillingTier     BillingTier  `json:"billing_tier"`
	Sessions24h     int          `json:"sessions_24h"`
	Calls24h        *int64       `json:"calls_24h"`
	CallsMeasure24h MeasureState `json:"calls_measure_24h"`
	Sessions7d      int          `json:"sessions_7d"`
	Calls7d         *int64       `json:"calls_7d"`
	CallsMeasure7d  MeasureState `json:"calls_measure_7d"`
	ActiveSeconds7d int64        `json:"active_seconds_7d"`
	LastActivityAt  *string      `json:"last_activity_at"`
	Available       bool         `json:"available"`
}

// UsageSubscriptionsSummary groups paid quota windows alongside free and local
// account activity rows over the trailing 24-hour window.
type UsageSubscriptionsSummary struct {
	Since string                 `json:"since"`
	Until string                 `json:"until"`
	Paid  []UsagePaidQuotaWindow `json:"paid"`
	Free  []UsageAccountActivity `json:"free"`
	Local []UsageAccountActivity `json:"local"`
}

// UsageHandoffCauseStats aggregates handoff outcomes and median duration for one cause.
type UsageHandoffCauseStats struct {
	Cause           UsageHandoffCause `json:"cause"`
	Succeeded       int               `json:"succeeded"`
	Failed          int               `json:"failed"`
	MedianDurationS *int64            `json:"median_duration_s"`
}

// UsageSleepSummary counts warm hibernations and wakes separately from handoffs.
type UsageSleepSummary struct {
	Hibernated int `json:"hibernated"`
	Woken      int `json:"woken"`
	WakeFailed int `json:"wake_failed"`
	Closed     int `json:"closed"`
}

// UsageHandoffsSummary carries handoff counts by cause and separate sleep/wake
// counts over [since, until), the span of the usage query. A cause with no
// recorded handoff has no row; a quota cause is not recorded, so it never has one.
type UsageHandoffsSummary struct {
	Since           string                   `json:"since"`
	Until           string                   `json:"until"`
	Succeeded       int                      `json:"succeeded"`
	Failed          int                      `json:"failed"`
	MedianDurationS *int64                   `json:"median_duration_s"`
	ByCause         []UsageHandoffCauseStats `json:"by_cause"`
	Sleep           UsageSleepSummary        `json:"sleep"`
}

// UsageContextCostBucket reports average model call cost for one context size range.
type UsageContextCostBucket struct {
	Bucket     UsageContextBucket `json:"bucket"`
	Calls      int64              `json:"calls"`
	AvgCostUSD *float64           `json:"avg_cost_usd"`
}

// UsageContextCostSummary reports call costs across context size buckets.
type UsageContextCostSummary struct {
	Since   string                   `json:"since"`
	Until   string                   `json:"until"`
	Buckets []UsageContextCostBucket `json:"buckets"`
}

// UsageRhythmBarGroup holds one group's measures inside a single rhythm bar.
type UsageRhythmBarGroup struct {
	Key      string             `json:"key"`
	Measures UsageMeasureTotals `json:"measures"`
}

// UsageRhythmBar holds the five measures (nullable when unknown) for one chart interval.
type UsageRhythmBar struct {
	Bar      int                   `json:"bar"`
	Start    string                `json:"start"`
	End      string                `json:"end"`
	Measures UsageMeasureTotals    `json:"measures"`
	ByGroup  []UsageRhythmBarGroup `json:"by_group,omitempty"`
}

// UsageSliceRange describes the selected time slice over the rhythm chart.
type UsageSliceRange struct {
	From     string             `json:"from"`
	To       string             `json:"to"`
	StartBar int                `json:"start_bar"`
	EndBar   int                `json:"end_bar"`
	Sessions int                `json:"sessions"`
	Measures UsageMeasureTotals `json:"measures"`
}

// UsageRhythm holds the interval-bucketed chart series, per-bar medians, and active slice.
type UsageRhythm struct {
	StepS    int                 `json:"step_s"`
	BarCount int                 `json:"bar_count"`
	Bars     []UsageRhythmBar    `json:"bars"`
	Median   UsageMeasureMedians `json:"median"`
	Slice    *UsageSliceRange    `json:"slice"`
}

// UsageCompareRow is one aggregated row in the Compare block.
type UsageCompareRow struct {
	Key           string             `json:"key"`
	Label         string             `json:"label"`
	BillingTier   *BillingTier       `json:"billing_tier"`
	ToolAccountID *int64             `json:"tool_account_id"`
	Color         *int               `json:"color"`
	Sessions      int                `json:"sessions"`
	Measures      UsageMeasureTotals `json:"measures"`
	SharePct      *float64           `json:"share_pct"`
}

// UsageCompare aggregates usage across the active slice for one dimension.
type UsageCompare struct {
	GroupBy  UsageGroupBy       `json:"group_by"`
	Sessions int                `json:"sessions"`
	Total    UsageMeasureTotals `json:"total"`
	Rows     []UsageCompareRow  `json:"rows"`
}

// UsageLineageStep describes one session in a handoff lineage chain (oldest to newest).
type UsageLineageStep struct {
	SessionID        int64              `json:"session_id"`
	Code             *string            `json:"code"`
	Role             *string            `json:"role"`
	Tool             string             `json:"tool"`
	Model            *string            `json:"model"`
	BillingTier      *BillingTier       `json:"billing_tier"`
	AccountLabel     *string            `json:"account_label"`
	StartedAt        string             `json:"started_at"`
	EndedAt          *string            `json:"ended_at"`
	HandoffCause     *UsageHandoffCause `json:"handoff_cause"`
	HandoffDurationS *int64             `json:"handoff_duration_s"`
	Relay            int                `json:"relay,omitempty"`
}

// UsageSessionMinuteEvent describes one notable event on a session minute.
type UsageSessionMinuteEvent struct {
	EventKind       UsageMinuteEventKind `json:"event_kind"`
	HandoffID       *int64               `json:"handoff_id"`
	TargetSessionID *int64               `json:"target_session_id"`
	ContextUsed     *int                 `json:"context_used"`
}

// UsageSessionMinuteItem reports the five measures and events for one session minute.
type UsageSessionMinuteItem struct {
	Minute         string                    `json:"minute"`
	WorkingSeconds int                       `json:"working_seconds"`
	Reasoning      *string                   `json:"reasoning"`
	Measures       UsageMeasureTotals        `json:"measures"`
	HitRatePct     *float64                  `json:"hit_rate_pct"`
	PauseSeconds   *int64                    `json:"pause_seconds"`
	Events         []UsageSessionMinuteEvent `json:"events"`
}

// UsageSessionItem is one session row returned by GET /api/v3/usage and shared
// with the Usage screen. Lineage and LineageCount are omitted until populated.
type UsageSessionItem struct {
	ID                  int64              `json:"id"`
	Code                *string            `json:"code"`
	Role                *string            `json:"role"`
	Agent               string             `json:"agent"`
	Tool                string             `json:"tool"`
	Machine             string             `json:"machine"`
	Repository          string             `json:"repository"`
	Model               *string            `json:"model"`
	Reasoning           *string            `json:"reasoning"`
	Level               *CognitiveLevel    `json:"level"`
	ToolAccountID       *int64             `json:"tool_account_id"`
	Provider            string             `json:"provider"`
	AccountLabel        *string            `json:"account_label"`
	BillingTier         *BillingTier       `json:"billing_tier"`
	Launcher            *string            `json:"launcher"`
	ThreadID            *int64             `json:"thread_id"`
	ThreadSubject       *string            `json:"thread_subject"`
	ContextUsed         *int               `json:"context_used"`
	ContextMax          *int               `json:"context_max"`
	ContextNature       *string            `json:"context_nature"`
	Open                bool               `json:"open"`
	StartedAt           string             `json:"started_at"`
	EndedAt             *string            `json:"ended_at"`
	Measures            UsageMeasureTotals `json:"measures"`
	EstimatedCostUSD    *float64           `json:"estimated_cost_usd"`
	QuotaSharePct       *float64           `json:"quota_share_pct,omitempty"`
	QuotaErrorMarginPct *float64           `json:"quota_error_margin_pct,omitempty"`
	Lineage             []UsageLineageStep `json:"lineage,omitempty"`
	LineageCount        *int               `json:"lineage_count,omitempty"`
}

// UsageResponse is the unified payload of GET /api/v3/usage, shared by the
// web screen calculations and `odea usage`. Optional block pointers are omitted
// until their respective sections are populated.
type UsageResponse struct {
	Now            string                     `json:"now"`
	Filter         UsageFilterState           `json:"filter"`
	Headline       *UsageHeadline             `json:"headline,omitempty"`
	Subscriptions  *UsageSubscriptionsSummary `json:"subscriptions,omitempty"`
	QuotaEstimates []UsagePaidQuotaEstimate   `json:"quota_estimates,omitempty"`
	Handoffs       *UsageHandoffsSummary      `json:"handoffs,omitempty"`
	ContextCost    *UsageContextCostSummary   `json:"context_cost,omitempty"`
	Rhythm         UsageRhythm                `json:"rhythm"`
	Compare        UsageCompare               `json:"compare"`
	Sessions       []UsageSessionItem         `json:"sessions"`
	// Unread names the parts that could not be read. The list of codes can grow:
	// ignore one you do not know.
	Unread []UnreadPart `json:"unread,omitempty"`
}

// UsageSessionMinutesResponse is the wire payload for per-session minute-level detail,
// shared by the web screen and `odea usage --session <id> --minutes`.
type UsageSessionMinutesResponse struct {
	SessionID     int64                    `json:"session_id"`
	Code          *string                  `json:"code"`
	Role          *string                  `json:"role"`
	ThreadID      *int64                   `json:"thread_id"`
	ThreadSubject *string                  `json:"thread_subject"`
	Tool          string                   `json:"tool"`
	Model         *string                  `json:"model"`
	BillingTier   *BillingTier             `json:"billing_tier"`
	AccountLabel  *string                  `json:"account_label"`
	From          string                   `json:"from"`
	To            string                   `json:"to"`
	Totals        UsageMeasureTotals       `json:"totals"`
	Lineage       []UsageLineageStep       `json:"lineage"`
	Minutes       []UsageSessionMinuteItem `json:"minutes"`
	// Unread names the parts that could not be read. The list of codes can grow:
	// ignore one you do not know.
	Unread []UnreadPart `json:"unread,omitempty"`
}
