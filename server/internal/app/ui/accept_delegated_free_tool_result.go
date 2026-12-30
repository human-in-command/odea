package ui

import (
	"time"

	"odea/server/internal/domain"
)

type AcceptDelegatedFreeToolResult struct {
	MachineID    int64
	Machine      string
	Tool         string
	State        domain.ChoiceState
	DecidedBy    string
	DecidedAt    time.Time
	DelegationID int64
}
