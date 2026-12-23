package apiv3

// UsageModelRow compares the launches of one model at one launch level. A paid
// row is also bound to one plan and one quota window; a free or local row has
// no share. Medians and the average are null when Enough is false, and a value
// nobody measured is null, never zero.
type UsageModelRow struct {
	Level          *CognitiveLevel `json:"level"`
	Model          string          `json:"model"`
	BillingTier    BillingTier     `json:"billing_tier"`
	ToolAccountID  *int64          `json:"tool_account_id"`
	AccountLabel   *string         `json:"account_label"`
	Provider       string          `json:"provider"`
	Window         *string         `json:"window"`
	Scope          *string         `json:"scope"`
	Launches       int             `json:"launches"`
	Enough         bool            `json:"enough"`
	MedianSharePct *float64        `json:"median_share_pct"`
	// MedianMarginPct is the margin of the median launch or launches.
	MedianMarginPct *float64 `json:"median_margin_pct"`
	// MeasureCount is the number of gauge measures behind the plan's margin.
	MeasureCount    *int     `json:"measure_count"`
	MedianRequests  *float64 `json:"median_requests"`
	MedianDurationS *float64 `json:"median_duration_s"`
	AverageHandoffs *float64 `json:"average_handoffs"`
	RanOut          int      `json:"ran_out"`
	Incidents       int      `json:"incidents"`
}

// UsageModelsResponse is the payload of GET /api/v3/ui/usage/models.
type UsageModelsResponse struct {
	Since       string `json:"since"`
	Until       string `json:"until"`
	MinLaunches int    `json:"min_launches"`
	// Paid are the launches on paid plans with a known share.
	Paid []UsageModelRow `json:"paid"`
	// Unshared are the launches on free plans and local models.
	Unshared []UsageModelRow `json:"unshared"`
	// UnknownShare counts finished launches left out because their share or
	// plan is unknown.
	UnknownShare int `json:"unknown_share"`
	// MixedPlans counts finished launches left out because they crossed plans.
	MixedPlans int `json:"mixed_plans"`
	// Unread names the parts that could not be read. The list of codes can grow:
	// ignore one you do not know.
	Unread []UnreadPart `json:"unread,omitempty"`
}
