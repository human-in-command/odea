package apiv3

type UsageSubscriptionWindow struct {
	Scope      string   `json:"scope"`
	Window     string   `json:"window"`
	ShareUsed  *float64 `json:"share_used"`
	ShareLeft  *float64 `json:"share_left"`
	ResetsAt   *string  `json:"resets_at"`
	StartsAt   *string  `json:"starts_at"`
	MeasuredAt string   `json:"measured_at"`
	Outdated   bool     `json:"outdated"`
}
