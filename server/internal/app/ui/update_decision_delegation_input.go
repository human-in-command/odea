package ui

type UpdateDecisionDelegationInput struct {
	DelegationID int64
	MachineIDs   []int64
	HasMachines  bool
	ExpiresAt    string
	HasExpiresAt bool
}
