package apiv3

const ActionAccountCredentialProbe = "odea/account.credential.probe"

type CredentialProbeParameters struct {
	MachineID     int64  `json:"machine_id"`
	Provider      string `json:"provider"`
	ToolAccountID int64  `json:"tool_account_id"`
}
