package ui

import (
	"encoding/json"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// Typed JSON contracts of the quotas endpoints: exact keys and nullability,
// nullable pointers, list fields non-nil so they serialize as [].

// quotaUsageSummary is the "usage_24h" bucket of an account.
type quotaUsageSummary struct {
	Tokens            int64                 `json:"tokens"`
	Input             int64                 `json:"input"`
	Output            int64                 `json:"output"`
	CacheRead         int64                 `json:"cache_read"`
	CacheWrite        int64                 `json:"cache_write"`
	CacheWriteMeasure domain.UIMeasureState `json:"cache_write_measure"`
	Requests          int64                 `json:"requests"`
	RequestsMeasure   domain.UIMeasureState `json:"requests_measure"`
	Sessions          int64                 `json:"sessions"`
}

// quotaUsage7d is the "usage_7d" bucket, with its trailing daily totals.
type quotaUsage7d struct {
	Tokens            int64                 `json:"tokens"`
	Input             int64                 `json:"input"`
	Output            int64                 `json:"output"`
	CacheRead         int64                 `json:"cache_read"`
	CacheWrite        int64                 `json:"cache_write"`
	CacheWriteMeasure domain.UIMeasureState `json:"cache_write_measure"`
	Requests          int64                 `json:"requests"`
	RequestsMeasure   domain.UIMeasureState `json:"requests_measure"`
	Sessions          int64                 `json:"sessions"`
	Daily             []int64               `json:"daily"`
}

// quotaWindowItem is one quota window row of an account.
type quotaWindowItem struct {
	Scope string `json:"scope"`
	// exception: provider-owned quota window name from free-form SQL column.
	Window      string                  `json:"window"`
	Utilization *float64                `json:"utilization"`
	Unit        domain.QuotaUnit        `json:"unit"`
	Official    bool                    `json:"official"`
	ResetsAt    *string                 `json:"resets_at"`
	MeasuredAt  string                  `json:"measured_at"`
	Source      string                  `json:"source"`
	Reliability domain.QuotaReliability `json:"reliability"`
	Machine     string                  `json:"machine"`
	// The independent quota the window measures, empty when the subscription has one or the window counts in all.
	QuotaKey string `json:"quota_key"`
	// The model limit inside a quota the window measures, empty for the quota itself.
	Sublimit string            `json:"sublimit"`
	Level    *apiv3.QuotaLevel `json:"level"`
	Outdated bool              `json:"outdated"`
	Used     *float64          `json:"used"`
	Limit    *float64          `json:"limit"`
}

type quotaAvailability struct {
	Available bool                      `json:"available"`
	Excluded  bool                      `json:"excluded"`
	Reason    domain.AvailabilityReason `json:"reason"`
	RetryAt   *string                   `json:"retry_at"`
	ResetsAt  *string                   `json:"resets_at"`
}

// quotaAllowanceItem is one quota of an account: what it has, where it stands and
// its pause.
type quotaAllowanceItem struct {
	apiv3.SubscriptionAllowance
	State        domain.AllowanceState `json:"state"`
	Level        *apiv3.QuotaLevel     `json:"level"`
	RetryAt      *string               `json:"retry_at"`
	RetryAttempt int                   `json:"retry_attempt"`
	RetryReason  *string               `json:"retry_reason"`
}

// quotaAccountItem is one account entry of GET /api/v3/ui/quotas.
type quotaAccountItem struct {
	ID                    int64                      `json:"id"`
	Provider              string                     `json:"provider"`
	ProviderLabel         string                     `json:"provider_label"`
	Label                 string                     `json:"label"`
	Type                  domain.ToolAccountType     `json:"type"`
	BillingTier           domain.BillingTier         `json:"billing_tier"`
	DetectedBillingTier   domain.BillingTier         `json:"detected_billing_tier"`
	BillingTierOverride   *domain.BillingTier        `json:"billing_tier_override"`
	EffectiveBillingTier  domain.BillingTier         `json:"effective_billing_tier"`
	BillingTierOverrideAt *string                    `json:"billing_tier_override_at"`
	PreferredTool         *string                    `json:"preferred_tool"`
	PromptCacheTTL        *apiv3.PromptCacheChoice   `json:"prompt_cache_ttl"`
	Key                   string                     `json:"key"`
	Plan                  *string                    `json:"plan"`
	ManualOnly            bool                       `json:"manual_only"`
	Suspended             bool                       `json:"suspended"`
	AutoPick              bool                       `json:"auto_pick"`
	Machines              []httpx.UiQuotaMachineItem `json:"machines"`
	Quotas                []quotaWindowItem          `json:"quotas"`
	Windows               []quotaWindowItem          `json:"windows"`
	Allowances            []quotaAllowanceItem       `json:"allowances"`
	ZDR                   domain.ZDRMark             `json:"zdr"`
	Supervised            bool                       `json:"supervised"`
	QuotaReadable         httpx.UiQuotaReadable      `json:"quota_readable"`
	RetryAt               *string                    `json:"retry_at"`
	RetryAttempt          int                        `json:"retry_attempt"`
	RetryReason           *string                    `json:"retry_reason"`
	Usage24h              quotaUsageSummary          `json:"usage_24h"`
	Usage7d               quotaUsage7d               `json:"usage_7d"`
	Availability          quotaAvailability          `json:"availability"`

	AccessMode              domain.AccessMode            `json:"access_mode"`
	CredentialCustody       domain.CredentialCustody     `json:"credential_custody"`
	CredentialState         domain.CredentialState       `json:"credential_state"`
	CredentialFingerprint   *string                      `json:"credential_fingerprint"`
	CredentialUpdatedAt     *string                      `json:"credential_updated_at"`
	MeasurementCapabilities quotaMeasurementCapabilities `json:"measurement_capabilities"`
	MachineAccess           []quotaMachineAccess         `json:"machine_access"`
	Consumption             *quotaKeyConsumption         `json:"consumption"`
	EntrustStopsTools       []string                     `json:"entrust_stops_tools"`
	EntrustFromMachines     []string                     `json:"entrust_from_machines"`
	KeyEntrustment          *quotaKeyEntrustment         `json:"key_entrustment"`
}

type quotaKeyConsumption struct {
	State   domain.KeyConsumptionState `json:"state"`
	Periods []quotaConsumptionPeriod   `json:"periods"`
}

type quotaConsumptionPeriod struct {
	Period         domain.ConsumptionPeriod `json:"period"`
	Tokens         int64                    `json:"tokens"`
	CostUSD        *float64                 `json:"cost_usd"`
	UnpricedModels []string                 `json:"unpriced_models"`
}

// quotasResponse is the top-level GET /api/v3/ui/quotas payload.
type quotasResponse struct {
	Now          string             `json:"now"`
	ToolAccounts []quotaAccountItem `json:"tool_accounts"`
	// Unread names the parts that could not be read. The list of codes can grow:
	// ignore one you do not know.
	Unread []apiv3.UnreadPart `json:"unread,omitempty"`
}

// quotasDegradedResponse is the payload served without a database: the three
// list aliases stay empty arrays and scopes stays an empty list.
type quotasDegradedResponse struct {
	Now          string             `json:"now"`
	Accounts     []quotaAccountItem `json:"accounts"`
	ToolAccounts []quotaAccountItem `json:"tool_accounts"`
	Items        []quotaAccountItem `json:"items"`
	Scopes       []string           `json:"scopes"`
}

// quotaReadingPoint is one [unix_ts, utilization] reading in a quota series.
type quotaReadingPoint struct {
	At          int64
	Utilization float64
}

// WebContractType declares the TypeScript tuple shape MarshalJSON writes.
func (quotaReadingPoint) WebContractType() string { return "[number, number]" }

// MarshalJSON encodes the reading as a 2-element JSON array.
func (p quotaReadingPoint) MarshalJSON() ([]byte, error) {
	return json.Marshal([2]any{p.At, p.Utilization})
}

// quotaForecastPoint is one [unix_ts, low, mid, high] projection point.
type quotaForecastPoint struct {
	At   int64
	Low  float64
	Mid  float64
	High float64
}

// WebContractType declares the TypeScript tuple shape MarshalJSON writes.
func (quotaForecastPoint) WebContractType() string { return "[number, number, number, number]" }

// MarshalJSON encodes the projection point as a 4-element JSON array.
func (p quotaForecastPoint) MarshalJSON() ([]byte, error) {
	return json.Marshal([4]any{p.At, p.Low, p.Mid, p.High})
}

// quotaForecast is the typed forecast object (null when history is too short).
type quotaForecast struct {
	Verdict      domain.QuotaForecastVerdict `json:"verdict"`
	FullAt       *string                     `json:"full_at"`
	FullEarliest *string                     `json:"full_earliest"`
	FullLatest   *string                     `json:"full_latest"`
	RecentPace   float64                     `json:"recent_pace"`
	UsualPace    float64                     `json:"usual_pace"`
	// [unix seconds, low, expected, high]
	Points []quotaForecastPoint `json:"points"`
}

// quotasForecastItem is one window series of GET /api/v3/ui/quotas/forecast.
type quotasForecastItem struct {
	ToolAccountID int64  `json:"tool_account_id"`
	Scope         string `json:"scope"`
	// Provider-owned quota window name.
	// exception: provider-owned quota window name from free-form SQL column.
	Window string `json:"window"`
	// start of the running period of a window longer than a week, null for the others
	StartsAt *string `json:"starts_at"`
	// [unix seconds, percent used], oldest first
	Readings []quotaReadingPoint `json:"readings"`
	// stretches without any measure, [unix seconds, unix seconds]
	Gaps [][2]int64 `json:"gaps"`
	// null without a recent reading of a window that resets
	Forecast *quotaForecast `json:"forecast"`
}

// quotasForecastResponse is the top-level forecast payload.
type quotasForecastResponse struct {
	Now    string               `json:"now"`
	Quotas []quotasForecastItem `json:"quotas"`
}

// AttachToolAccountResponse is the attach response.
type AttachToolAccountResponse struct {
	OK            bool   `json:"ok"`
	Attached      bool   `json:"attached"`
	Machine       string `json:"machine"`
	ToolAccountID int64  `json:"tool_account_id"`
	AccountID     int64  `json:"account_id"`
	AttachedTo    int64  `json:"attached_to"`
}

// DetachToolAccountResponse is the detach response.
type DetachToolAccountResponse struct {
	OK        bool   `json:"ok"`
	AccountID int64  `json:"account_id"`
	Machine   string `json:"machine"`
	Detached  bool   `json:"detached"`
}

// SetManualOnlyResponse is the manual-only response.
type SetManualOnlyResponse struct {
	AccountID  int64 `json:"account_id"`
	ManualOnly bool  `json:"manual_only"`
}

// SetAutoPickResponse is the auto-pick response.
type SetAutoPickResponse struct {
	AccountID int64 `json:"account_id"`
	AutoPick  bool  `json:"auto_pick"`
}

// SetPreferredToolResponse is the preferred-tool response.
type SetPreferredToolResponse struct {
	AccountID     int64   `json:"account_id"`
	PreferredTool *string `json:"preferred_tool"`
}

type setPromptCacheTTLResponse struct {
	AccountID      int64                    `json:"account_id"`
	PromptCacheTTL *apiv3.PromptCacheChoice `json:"prompt_cache_ttl"`
}

// SetBillingTierResponse is the billing-tier response.
type SetBillingTierResponse struct {
	AccountID             int64               `json:"account_id"`
	BillingTier           domain.BillingTier  `json:"billing_tier"`
	DetectedBillingTier   domain.BillingTier  `json:"detected_billing_tier"`
	BillingTierOverride   *domain.BillingTier `json:"billing_tier_override"`
	EffectiveBillingTier  domain.BillingTier  `json:"effective_billing_tier"`
	BillingTierOverrideAt *string             `json:"billing_tier_override_at"`
}

// SetSuspendedResponse is the suspend/resume response.
type SetSuspendedResponse struct {
	AccountID int64  `json:"account_id"`
	Provider  string `json:"provider"`
	Suspended bool   `json:"suspended"`
}

// endToolAccountResponse is the end-subscription response.
type endToolAccountResponse struct {
	AccountID int64  `json:"account_id"`
	Ended     bool   `json:"ended"`
	EndedAt   string `json:"ended_at"`
}

// enrichQuotaAccountEntry attaches active failure->retry_at backoff fields and
// trailing 24h / 7d real consumption summaries onto a quotas account entry.
func enrichQuotaAccountEntry(
	entry *quotaAccountItem,
	accountID int64,
	fallbackProvider string,
	capsRaw []byte,
	usageSummary httpx.OwnerAccountUsageSummary,
	now time.Time,
) {
	if active := domain.ActiveAccountBackoff(capsRaw, domain.PauseKeys(capsRaw), now); active != nil {
		retryAt := active.Until.UTC().Format(time.RFC3339Nano)
		entry.RetryAt = &retryAt
		entry.RetryAttempt = active.N
		entry.RetryReason = httpx.NullableStrPtr(active.Reason)
	} else {
		entry.RetryAt = nil
		entry.RetryAttempt = 0
		entry.RetryReason = nil
	}

	var sum httpx.AccountUsageSummary
	if s, ok := usageSummary.ByAccount[accountID]; ok {
		sum = s
	} else if s, ok := usageSummary.ByProvider[fallbackProvider]; ok {
		sum = s
	}

	entry.Usage24h = quotaUsageSummary{
		Tokens:            sum.Last24h.Tokens,
		Input:             sum.Last24h.Input,
		Output:            sum.Last24h.Output,
		CacheRead:         sum.Last24h.CacheRead,
		CacheWrite:        sum.Last24h.CacheWrite,
		CacheWriteMeasure: domain.UIMeasureStateOf(!usageSummary.Unreadable, sum.Last24h.CacheWriteReported),
		Requests:          sum.Last24h.Requests,
		RequestsMeasure:   domain.UIMeasureStateOf(!usageSummary.Unreadable, sum.Last24h.RequestsReported),
		Sessions:          sum.Last24h.Sessions,
	}
	daily := make([]int64, 7)
	copy(daily, sum.Daily7d[:])
	entry.Usage7d = quotaUsage7d{
		Tokens:            sum.Last7d.Tokens,
		Input:             sum.Last7d.Input,
		Output:            sum.Last7d.Output,
		CacheRead:         sum.Last7d.CacheRead,
		CacheWrite:        sum.Last7d.CacheWrite,
		CacheWriteMeasure: domain.UIMeasureStateOf(!usageSummary.Unreadable, sum.Last7d.CacheWriteReported),
		Requests:          sum.Last7d.Requests,
		RequestsMeasure:   domain.UIMeasureStateOf(!usageSummary.Unreadable, sum.Last7d.RequestsReported),
		Sessions:          sum.Last7d.Sessions,
		Daily:             daily,
	}
}

// QuotaHistoryPoint is one measurement of GET /api/v3/ui/quotas/history;
// null utilization or resets_at render as null.
type QuotaHistoryPoint struct {
	AccountID     int64  `json:"account_id"`
	ToolAccountID int64  `json:"tool_account_id"`
	Scope         string `json:"scope"`
	// Provider-owned quota window name.
	// exception: provider-owned quota window name from free-form SQL column.
	Window      string   `json:"window"`
	Utilization *float64 `json:"utilization"`
	ResetsAt    *string  `json:"resets_at"`
	MeasuredAt  string   `json:"measured_at"`
}

// quotaHistoryResponse is the top-level GET /api/v3/ui/quotas/history payload.
// measurements is [] when empty, never null.
type quotaHistoryResponse struct {
	Now          string              `json:"now"`
	SinceMin     int                 `json:"since_min"`
	Measurements []QuotaHistoryPoint `json:"measurements"`
}

// planTokenPoint is one [hour_index, tokens] point; empty hours are absent.
type planTokenPoint struct {
	Hour   int
	Tokens int64
}

func (planTokenPoint) WebContractType() string { return "[number, number]" }

func (p planTokenPoint) MarshalJSON() ([]byte, error) {
	return json.Marshal([2]any{p.Hour, p.Tokens})
}

// planTokenTool is one tool entry of the token-history payload.
type planTokenTool struct {
	Tool   string           `json:"tool"`
	Points []planTokenPoint `json:"points"`
}

// planTokenHistoryResponse is the top-level token-history payload.
type planTokenHistoryResponse struct {
	Now     string          `json:"now"`
	Start   string          `json:"start"`
	StepMin int             `json:"step_min"`
	Tools   []planTokenTool `json:"tools"`
}
