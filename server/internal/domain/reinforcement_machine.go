package domain

import "time"

type ReinforcementMachine struct {
	MachineID       int64
	MachineName     string
	ConnectorSeenAt *time.Time
	SessionSeenAt   *time.Time
}
