package apiv3

type UsageSubscriptionItem struct {
	ID           int64                         `json:"id"`
	Name         string                        `json:"name"`
	Provider     string                        `json:"provider"`
	BillingTier  BillingTier                   `json:"billing_tier"`
	Availability UsageSubscriptionAvailability `json:"availability"`
	Windows      []UsageSubscriptionWindow     `json:"windows"`
	Credits      []UsageSubscriptionCredit     `json:"credits"`
}
