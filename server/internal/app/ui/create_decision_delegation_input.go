package ui

type CreateDecisionDelegationInput struct {
	AgentRef   string
	Kind       string
	MachineIDs []int64
	ExpiresAt  string
}
