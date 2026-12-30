package ui

import (
	"time"

	"odea/server/internal/domain"
)

type CreateDecisionDelegationParams struct {
	OwnerUserID int64
	AgentID     int64
	AgentHandle string
	Kind        domain.DecisionDelegationKind
	MachineIDs  []int64
	ExpiresAt   time.Time
	Now         time.Time
}
