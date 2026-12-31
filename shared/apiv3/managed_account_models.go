package apiv3

import "encoding/json"

type ManagedAccountModels struct {
	ToolAccountID int64             `json:"tool_account_id"`
	Models        []json.RawMessage `json:"models"`
}
