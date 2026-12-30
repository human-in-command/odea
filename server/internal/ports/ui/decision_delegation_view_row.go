package ui

import (
	"time"

	"odea/server/internal/domain"
)

type DecisionDelegationViewRow struct {
	ID               int64
	OwnerUserID      int64
	AgentID          int64
	AgentName        string
	AgentMachineName string
	Kind             domain.DecisionDelegationKind
	Machines         []DecisionDelegationMachineRef
	ExpiresAt        time.Time
	GrantedAt        time.Time
	UpdatedAt        *time.Time
	WithdrawnAt      *time.Time
}
