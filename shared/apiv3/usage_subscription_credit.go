package apiv3

type UsageSubscriptionCredit struct {
	QuotaKey   string   `json:"quota_key"`
	ExpiresAt  string   `json:"expires_at"`
	ShareLeft  *float64 `json:"share_left"`
	MeasuredAt *string  `json:"measured_at"`
}
