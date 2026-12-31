package apiv3

import "time"

type KeyEntrustment struct {
	ID            int64                      `json:"id"`
	ToolAccountID int64                      `json:"tool_account_id"`
	Machine       string                     `json:"machine"`
	State         CredentialEntrustmentState `json:"state"`
	StopsTools    []string                   `json:"stops_tools"`
	ExpiresAt     time.Time                  `json:"expires_at"`
}
