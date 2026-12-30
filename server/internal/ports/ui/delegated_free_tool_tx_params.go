package ui

import "time"

type DelegatedFreeToolTxParams struct {
	OwnerUserID int64
	AgentID     int64
	SessionID   int64
	MachineName string
	Tool        string
	DecidedBy   string
	Now         time.Time
}
