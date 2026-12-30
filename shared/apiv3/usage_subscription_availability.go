package apiv3

type UsageSubscriptionAvailability struct {
	Available       bool               `json:"available"`
	Excluded        bool               `json:"excluded"`
	Reason          AvailabilityReason `json:"reason"`
	NextAvailableAt *string            `json:"next_available_at"`
}
