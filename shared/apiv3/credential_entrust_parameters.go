package apiv3

const ActionAccountCredentialEntrust = "odea/account.credential.entrust"

type CredentialEntrustParameters struct {
	AccountKey    string `json:"account_key"`
	MachineID     int64  `json:"machine_id"`
	Provider      string `json:"provider"`
	ToolAccountID int64  `json:"tool_account_id"`
}
