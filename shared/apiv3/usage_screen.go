package apiv3

import (
	"fmt"
	"strings"
)

// BillingTier classifies how an account is billed for ordered automatic choice:
// local endpoints first, then free accounts, then paid accounts.
type BillingTier string

const (
	BillingTierLocal BillingTier = "local"
	BillingTierFree  BillingTier = "free"
	BillingTierPaid  BillingTier = "paid"
)

// AllBillingTiers returns every canonical billing tier value, in preference order
// for ordered automatic account choice: local endpoints first, then free, then paid.
func AllBillingTiers() []BillingTier {
	return []BillingTier{BillingTierLocal, BillingTierFree, BillingTierPaid}
}

// Valid reports whether t is in the closed list of BillingTier values.
func (t BillingTier) Valid() bool {
	return t == BillingTierLocal || t == BillingTierFree || t == BillingTierPaid
}

// ParseBillingTier normalizes raw (trimmed, lowercased) and reports whether it
// names one of the canonical billing tiers; empty or unknown returns ("", false).
func ParseBillingTier(raw string) (BillingTier, bool) {
	t := BillingTier(strings.ToLower(strings.TrimSpace(raw)))
	if !t.Valid() {
		return "", false
	}
	return t, true
}

// QuotaForecastVerdict is the verdict of a quota forecast.
type QuotaForecastVerdict string

const (
	QuotaForecastVerdictFull          QuotaForecastVerdict = "full"
	QuotaForecastVerdictRunsOut       QuotaForecastVerdict = "runs_out"
	QuotaForecastVerdictLikelyRunsOut QuotaForecastVerdict = "likely_runs_out"
	QuotaForecastVerdictLikelyHolds   QuotaForecastVerdict = "likely_holds"
	QuotaForecastVerdictHolds         QuotaForecastVerdict = "holds"
	QuotaForecastVerdictUnknown       QuotaForecastVerdict = "unknown"
)

// AllQuotaForecastVerdicts returns every quota forecast verdict.
func AllQuotaForecastVerdicts() []QuotaForecastVerdict {
	return []QuotaForecastVerdict{
		QuotaForecastVerdictFull,
		QuotaForecastVerdictRunsOut,
		QuotaForecastVerdictLikelyRunsOut,
		QuotaForecastVerdictLikelyHolds,
		QuotaForecastVerdictHolds,
		QuotaForecastVerdictUnknown,
	}
}

// Valid reports whether v is in the closed list of QuotaForecastVerdict values.
func (v QuotaForecastVerdict) Valid() bool {
	for _, item := range AllQuotaForecastVerdicts() {
		if v == item {
			return true
		}
	}
	return false
}

// QuotaEstimateState reports whether a paid subscription's quota share estimate
// has enough gauge and session measures behind its error margin.
type QuotaEstimateState string

const (
	QuotaEstimateMeasured          QuotaEstimateState = "measured"
	QuotaEstimateInsufficientGauge QuotaEstimateState = "insufficient_gauge"
	QuotaEstimateNoSessionMeasures QuotaEstimateState = "no_session_measures"
)

// AllQuotaEstimateStates returns every valid QuotaEstimateState value.
func AllQuotaEstimateStates() []QuotaEstimateState {
	return []QuotaEstimateState{
		QuotaEstimateMeasured,
		QuotaEstimateInsufficientGauge,
		QuotaEstimateNoSessionMeasures,
	}
}

// Valid reports whether s is in the closed list of QuotaEstimateState values.
func (s QuotaEstimateState) Valid() bool {
	for _, item := range AllQuotaEstimateStates() {
		if s == item {
			return true
		}
	}
	return false
}

// CognitiveLevel is a launch intelligence tier slug.
type CognitiveLevel string

const (
	CognitiveLevelBasic    CognitiveLevel = "basic"
	CognitiveLevelStandard CognitiveLevel = "standard"
	CognitiveLevelAdvanced CognitiveLevel = "advanced"
	CognitiveLevelExpert   CognitiveLevel = "expert"
	CognitiveLevelMax      CognitiveLevel = "max"
)

// AllCognitiveLevels returns every cognitive level.
func AllCognitiveLevels() []CognitiveLevel {
	return []CognitiveLevel{
		CognitiveLevelBasic,
		CognitiveLevelStandard,
		CognitiveLevelAdvanced,
		CognitiveLevelExpert,
		CognitiveLevelMax,
	}
}

// Valid reports whether l is in the closed list of CognitiveLevel values.
func (l CognitiveLevel) Valid() bool {
	for _, item := range AllCognitiveLevels() {
		if l == item {
			return true
		}
	}
	return false
}

// UsageWindowName is a named time window for the usage endpoints and CLI.
type UsageWindowName string

const (
	UsageWindow15m    UsageWindowName = "15m"
	UsageWindow1h     UsageWindowName = "1h"
	UsageWindow5h     UsageWindowName = "5h"
	UsageWindow24h    UsageWindowName = "24h"
	UsageWindow7d     UsageWindowName = "7d"
	UsageWindow30d    UsageWindowName = "30d"
	UsageWindow90d    UsageWindowName = "90d"
	UsageWindowAll    UsageWindowName = "all"
	UsageWindowCustom UsageWindowName = "custom"
)

// AllUsageWindowNames returns every usage window name.
func AllUsageWindowNames() []UsageWindowName {
	return []UsageWindowName{
		UsageWindow15m,
		UsageWindow1h,
		UsageWindow5h,
		UsageWindow24h,
		UsageWindow7d,
		UsageWindow30d,
		UsageWindow90d,
		UsageWindowAll,
		UsageWindowCustom,
	}
}

// Valid reports whether w is in the closed list of UsageWindowName values.
func (w UsageWindowName) Valid() bool {
	for _, item := range AllUsageWindowNames() {
		if w == item {
			return true
		}
	}
	return false
}

// UsageMetric selects one of the five canonical usage measures.
type UsageMetric string

const (
	UsageMetricCalls      UsageMetric = "calls"
	UsageMetricInput      UsageMetric = "input"
	UsageMetricCacheWrite UsageMetric = "cache_write"
	UsageMetricCacheRead  UsageMetric = "cache_read"
	UsageMetricOutput     UsageMetric = "output"
)

// AllUsageMetrics returns every usage metric.
func AllUsageMetrics() []UsageMetric {
	return []UsageMetric{
		UsageMetricCalls,
		UsageMetricInput,
		UsageMetricCacheWrite,
		UsageMetricCacheRead,
		UsageMetricOutput,
	}
}

// Valid reports whether m is in the closed list of UsageMetric values.
func (m UsageMetric) Valid() bool {
	for _, item := range AllUsageMetrics() {
		if m == item {
			return true
		}
	}
	return false
}

// ParseUsageMetric validates raw against the closed list of UsageMetric values.
func ParseUsageMetric(raw string) (UsageMetric, error) {
	m := UsageMetric(strings.ToLower(strings.TrimSpace(raw)))
	if !m.Valid() {
		return "", fmt.Errorf("unknown usage metric %q (closed list: calls, input, cache_write, cache_read, output)", raw)
	}
	return m, nil
}

// UsageGroupBy selects the comparison dimension shared by the screen and `odea usage`.
type UsageGroupBy string

const (
	UsageGroupByLevel       UsageGroupBy = "level"
	UsageGroupByBillingTier UsageGroupBy = "billing_tier"
	UsageGroupByTool        UsageGroupBy = "tool"
	UsageGroupByAccount     UsageGroupBy = "account"
	UsageGroupByModel       UsageGroupBy = "model"
	UsageGroupByProject     UsageGroupBy = "project"
	UsageGroupByThread      UsageGroupBy = "thread"
	UsageGroupBySession     UsageGroupBy = "session"
)

// AllUsageGroupBys returns every usage comparison dimension.
func AllUsageGroupBys() []UsageGroupBy {
	return []UsageGroupBy{
		UsageGroupByLevel,
		UsageGroupByBillingTier,
		UsageGroupByTool,
		UsageGroupByAccount,
		UsageGroupByModel,
		UsageGroupByProject,
		UsageGroupByThread,
		UsageGroupBySession,
	}
}

// Valid reports whether g is in the closed list of UsageGroupBy values.
func (g UsageGroupBy) Valid() bool {
	for _, item := range AllUsageGroupBys() {
		if g == item {
			return true
		}
	}
	return false
}

// ParseUsageGroupBy validates raw against the closed list of UsageGroupBy values.
func ParseUsageGroupBy(raw string) (UsageGroupBy, error) {
	g := UsageGroupBy(strings.ToLower(strings.TrimSpace(raw)))
	if !g.Valid() {
		return "", fmt.Errorf("unknown usage group_by %q (closed list: level, billing_tier, tool, account, model, project, thread, session)", raw)
	}
	return g, nil
}

// UsageBillingTierFilter is the billing-tier query/CLI filter value (`all` or a BillingTier).
type UsageBillingTierFilter string

const (
	UsageBillingTierFilterAll   UsageBillingTierFilter = "all"
	UsageBillingTierFilterPaid  UsageBillingTierFilter = "paid"
	UsageBillingTierFilterFree  UsageBillingTierFilter = "free"
	UsageBillingTierFilterLocal UsageBillingTierFilter = "local"
)

// AllUsageBillingTierFilters returns every accepted billing-tier filter value.
func AllUsageBillingTierFilters() []UsageBillingTierFilter {
	return []UsageBillingTierFilter{
		UsageBillingTierFilterAll,
		UsageBillingTierFilterPaid,
		UsageBillingTierFilterFree,
		UsageBillingTierFilterLocal,
	}
}

// Valid reports whether f is in the closed list of UsageBillingTierFilter values.
func (f UsageBillingTierFilter) Valid() bool {
	for _, item := range AllUsageBillingTierFilters() {
		if f == item {
			return true
		}
	}
	return false
}

// ParseUsageBillingTierFilter validates raw and maps `all` to nil or a BillingTier pointer.
func ParseUsageBillingTierFilter(raw string) (*BillingTier, error) {
	f := UsageBillingTierFilter(strings.ToLower(strings.TrimSpace(raw)))
	if !f.Valid() {
		return nil, fmt.Errorf("unknown billing_tier %q (closed list: all, paid, free, local)", raw)
	}
	if f == UsageBillingTierFilterAll {
		return nil, nil
	}
	tier := BillingTier(f)
	return &tier, nil
}

// UsageHeadlineCase is the closed-list verdict of the 24-hour overview headline,
// derived directly from ForecastQuota / ForecastMonth verdicts.
type UsageHeadlineCase string

const (
	UsageHeadlineExhausted    UsageHeadlineCase = "exhausted"
	UsageHeadlineRunsOut      UsageHeadlineCase = "runs_out"
	UsageHeadlineHolds        UsageHeadlineCase = "holds"
	UsageHeadlineInsufficient UsageHeadlineCase = "insufficient"
)

// AllUsageHeadlineCases returns every headline verdict case.
func AllUsageHeadlineCases() []UsageHeadlineCase {
	return []UsageHeadlineCase{
		UsageHeadlineExhausted,
		UsageHeadlineRunsOut,
		UsageHeadlineHolds,
		UsageHeadlineInsufficient,
	}
}

// Valid reports whether c is in the closed list of UsageHeadlineCase values.
func (c UsageHeadlineCase) Valid() bool {
	for _, item := range AllUsageHeadlineCases() {
		if c == item {
			return true
		}
	}
	return false
}

// UsageHandoffCause classifies why a handoff occurred (sleep/wake counted separately).
type UsageHandoffCause string

const (
	UsageHandoffCauseContext UsageHandoffCause = "context"
	UsageHandoffCauseQuota   UsageHandoffCause = "quota"
	UsageHandoffCauseManual  UsageHandoffCause = "manual"
)

// AllUsageHandoffCauses returns every handoff cause.
func AllUsageHandoffCauses() []UsageHandoffCause {
	return []UsageHandoffCause{
		UsageHandoffCauseContext,
		UsageHandoffCauseQuota,
		UsageHandoffCauseManual,
	}
}

// Valid reports whether c is in the closed list of UsageHandoffCause values.
func (c UsageHandoffCause) Valid() bool {
	for _, item := range AllUsageHandoffCauses() {
		if c == item {
			return true
		}
	}
	return false
}

// UsageContextBucket classifies model call context size for average call cost.
type UsageContextBucket string

const (
	UsageContextBucketLt100k   UsageContextBucket = "lt_100k"
	UsageContextBucket100k200k UsageContextBucket = "100k_200k"
	UsageContextBucket200k300k UsageContextBucket = "200k_300k"
	UsageContextBucketGt300k   UsageContextBucket = "gt_300k"
)

// AllUsageContextBuckets returns every context-size cost bucket.
func AllUsageContextBuckets() []UsageContextBucket {
	return []UsageContextBucket{
		UsageContextBucketLt100k,
		UsageContextBucket100k200k,
		UsageContextBucket200k300k,
		UsageContextBucketGt300k,
	}
}

// Valid reports whether b is in the closed list of UsageContextBucket values.
func (b UsageContextBucket) Valid() bool {
	for _, item := range AllUsageContextBuckets() {
		if b == item {
			return true
		}
	}
	return false
}

// UsageMinuteEventKind classifies notable events attached to one session minute.
type UsageMinuteEventKind string

const (
	UsageMinuteEventColdReload    UsageMinuteEventKind = "cold_reload"
	UsageMinuteEventCacheLoss     UsageMinuteEventKind = "cache_loss"
	UsageMinuteEventHandoffOut    UsageMinuteEventKind = "handoff_out"
	UsageMinuteEventHandoffFailed UsageMinuteEventKind = "handoff_failed"
	UsageMinuteEventHibernate     UsageMinuteEventKind = "hibernate"
	UsageMinuteEventWake          UsageMinuteEventKind = "wake"
)

// AllUsageMinuteEventKinds returns every minute-detail event kind.
func AllUsageMinuteEventKinds() []UsageMinuteEventKind {
	return []UsageMinuteEventKind{
		UsageMinuteEventColdReload,
		UsageMinuteEventCacheLoss,
		UsageMinuteEventHandoffOut,
		UsageMinuteEventHandoffFailed,
		UsageMinuteEventHibernate,
		UsageMinuteEventWake,
	}
}

// Valid reports whether k is in the closed list of UsageMinuteEventKind values.
func (k UsageMinuteEventKind) Valid() bool {
	for _, item := range AllUsageMinuteEventKinds() {
		if k == item {
			return true
		}
	}
	return false
}
