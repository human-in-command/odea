package domain

import "odea/shared/apiv3"

// Type aliases for the closed lists shared between domain calculations, HTTP
// wire DTOs, and the `odea usage` CLI in shared/apiv3.
type (
	UsageMetric            = apiv3.UsageMetric
	UsageGroupBy           = apiv3.UsageGroupBy
	UsageBillingTierFilter = apiv3.UsageBillingTierFilter
	UsageHeadlineCase      = apiv3.UsageHeadlineCase
	UsageHandoffCause      = apiv3.UsageHandoffCause
	UsageContextBucket     = apiv3.UsageContextBucket
	UsageMinuteEventKind   = apiv3.UsageMinuteEventKind
)

// UsageMetric constants.
const (
	UsageMetricCalls      = apiv3.UsageMetricCalls
	UsageMetricInput      = apiv3.UsageMetricInput
	UsageMetricCacheWrite = apiv3.UsageMetricCacheWrite
	UsageMetricCacheRead  = apiv3.UsageMetricCacheRead
	UsageMetricOutput     = apiv3.UsageMetricOutput
)

// UsageGroupBy constants.
const (
	UsageGroupByLevel       = apiv3.UsageGroupByLevel
	UsageGroupByBillingTier = apiv3.UsageGroupByBillingTier
	UsageGroupByTool        = apiv3.UsageGroupByTool
	UsageGroupByAccount     = apiv3.UsageGroupByAccount
	UsageGroupByModel       = apiv3.UsageGroupByModel
	UsageGroupByProject     = apiv3.UsageGroupByProject
	UsageGroupByThread      = apiv3.UsageGroupByThread
	UsageGroupBySession     = apiv3.UsageGroupBySession
)

// UsageHeadlineCase constants.
const (
	UsageHeadlineExhausted    = apiv3.UsageHeadlineExhausted
	UsageHeadlineRunsOut      = apiv3.UsageHeadlineRunsOut
	UsageHeadlineHolds        = apiv3.UsageHeadlineHolds
	UsageHeadlineInsufficient = apiv3.UsageHeadlineInsufficient
)

// UsageHandoffCause constants.
const (
	UsageHandoffCauseContext = apiv3.UsageHandoffCauseContext
	UsageHandoffCauseQuota   = apiv3.UsageHandoffCauseQuota
	UsageHandoffCauseManual  = apiv3.UsageHandoffCauseManual
)

// UsageContextBucket constants.
const (
	UsageContextBucketLt100k   = apiv3.UsageContextBucketLt100k
	UsageContextBucket100k200k = apiv3.UsageContextBucket100k200k
	UsageContextBucket200k300k = apiv3.UsageContextBucket200k300k
	UsageContextBucketGt300k   = apiv3.UsageContextBucketGt300k
)

// UsageMinuteEventKind constants.
const (
	UsageMinuteEventColdReload    = apiv3.UsageMinuteEventColdReload
	UsageMinuteEventCacheLoss     = apiv3.UsageMinuteEventCacheLoss
	UsageMinuteEventHandoffOut    = apiv3.UsageMinuteEventHandoffOut
	UsageMinuteEventHandoffFailed = apiv3.UsageMinuteEventHandoffFailed
	UsageMinuteEventHibernate     = apiv3.UsageMinuteEventHibernate
	UsageMinuteEventWake          = apiv3.UsageMinuteEventWake
)
