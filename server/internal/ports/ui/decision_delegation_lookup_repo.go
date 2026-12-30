package ui

import (
	"context"

	"odea/server/internal/domain"
)

type DecisionDelegationLookupRepository interface {
	ResolveDelegationAgentByID(ctx context.Context, ownerUserID, agentID int64) (UIOwnedAgentRow, error)
	ResolveDelegationAgentByHandle(ctx context.Context, ownerUserID int64, agentName, machineName string) (UIOwnedAgentRow, error)
	ListOwnedMachinesByIDs(ctx context.Context, ownerUserID int64, machineIDs []int64) ([]domain.Machine, error)
	IsLiaisonSession(ctx context.Context, sessionID int64) (bool, error)
}
