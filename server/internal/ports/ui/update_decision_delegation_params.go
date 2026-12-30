package ui

import "time"

type UpdateDecisionDelegationParams struct {
	OwnerUserID  int64
	DelegationID int64
	MachineIDs   []int64
	ExpiresAt    time.Time
	Now          time.Time
}
