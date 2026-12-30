package ui

import "odea/server/internal/domain"

type DelegatedFreeToolContext struct {
	MachineID          int64
	MachineName        string
	MachineOwnerUserID int64
	MachineRetired     bool
	ToolInstalled      bool
	ToolState          string
	Accounts           []domain.DelegatedToolAccount
	Delegations        []domain.DecisionDelegation
}
