package apiv3

type UsageSubscriptionsResponse struct {
	Now           string                  `json:"now"`
	Subscriptions []UsageSubscriptionItem `json:"subscriptions"`
}
