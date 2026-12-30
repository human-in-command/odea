package apiv3

type AcceptFreeToolResponse struct {
	MachineID    int64       `json:"machine_id"`
	Machine      string      `json:"machine"`
	Tool         string      `json:"tool"`
	State        ChoiceState `json:"state"`
	DecidedBy    string      `json:"decided_by"`
	DecidedAt    string      `json:"decided_at"`
	DelegationID int64       `json:"delegation_id"`
}
