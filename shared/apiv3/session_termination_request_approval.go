package apiv3

type SessionTerminationRequestApproval struct {
	Request  SessionTerminationRequest `json:"request"`
	ActionID int64                     `json:"action_id"`
}
