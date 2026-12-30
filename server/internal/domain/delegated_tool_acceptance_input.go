package domain

import "time"

type DelegatedToolAcceptanceInput struct {
	Actor              Actor
	IsLiaison          bool
	MachineID          int64
	MachineName        string
	MachineOwnerUserID int64
	MachineRetired     bool
	Tool               string
	ToolInstalled      bool
	ToolState          string
	Accounts           []DelegatedToolAccount
	Delegations        []DecisionDelegation
	Now                time.Time
}
