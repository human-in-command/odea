package apiv3

type ManagedAccount struct {
	ToolAccountID int64           `json:"tool_account_id"`
	Provider      string          `json:"provider"`
	Key           string          `json:"key"`
	Label         string          `json:"label"`
	AccountType   ToolAccountType `json:"account_type"`
	AccessMode    AccessMode      `json:"access_mode"`
	Payer         AllowancePayer  `json:"payer"`
}
