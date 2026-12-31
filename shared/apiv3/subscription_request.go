package apiv3

import "time"

type SubscriptionRequest struct {
	ID            int64                      `json:"id"`
	ToolAccountID int64                      `json:"tool_account_id"`
	Setting       SubscriptionSetting        `json:"setting"`
	ValueBefore   string                     `json:"value_before"`
	Value         string                     `json:"value"`
	State         CredentialEntrustmentState `json:"state"`
	ExpiresAt     time.Time                  `json:"expires_at"`
}
