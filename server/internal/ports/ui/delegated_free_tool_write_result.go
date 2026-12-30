package ui

import "time"

type DelegatedFreeToolWriteResult struct {
	MachineID    int64
	MachineName  string
	Tool         string
	DecidedBy    string
	DecidedAt    time.Time
	DelegationID int64
}
