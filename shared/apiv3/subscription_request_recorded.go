package apiv3

type SubscriptionRequestRecorded struct {
	Request SubscriptionRequest `json:"request"`
	Created bool                `json:"created"`
}
