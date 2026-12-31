package ui

import (
	"context"
	"time"
)

type UIOwnedAgentRow struct {
	ID          int64
	Name        string
	MachineName string
}

type UIOpenAgentSessionRow struct {
	ID   int64
	Code string
	Role string
}

type UIAvailabilityMutationRow struct {
	AgentID          int64
	TeamID           int64
	Direction        string
	ExpiresAt        *time.Time
	LiaisonSessionID *int64
}

type UILiaisonLaunchContextRow struct {
	AgentName        string
	AgentType        string
	AgentRepo        string
	MachineName      string
	MachineRetiredAt *time.Time
	TeamName         string
	OrgName          string
	OwnerDisplayName string
}

type CreateAvailabilityTxParams struct {
	ActorUserID      int64
	AgentID          int64
	AgentHandle      string
	TeamID           int64
	TeamName         string
	Direction        string
	ExpiresAt        *time.Time
	LiaisonMode      string
	LiaisonSessionID *int64
	Now              time.Time
}

type UpdateAvailabilityTxParams struct {
	ActorUserID      int64
	AvailabilityID   int64
	Direction        string
	ExpiresAt        *time.Time
	LiaisonMode      string
	LiaisonSessionID *int64
	Now              time.Time
}

type RevokeAvailabilityTxParams struct {
	ActorUserID    int64
	AvailabilityID int64
	AgentID        int64
	TeamID         int64
	Now            time.Time
}

type UIAvailabilityLiaisonLookupRepository interface {
	ResolveOwnedAgentByID(ctx context.Context, userID, agentID int64) (UIOwnedAgentRow, error)
	ResolveOwnedAgentByHandle(ctx context.Context, userID int64, agentName, machineName string) (UIOwnedAgentRow, error)
	ListOpenSessionsForAgent(ctx context.Context, agentID int64) ([]UIOpenAgentSessionRow, error)
	IsLiaisonSessionConflicting(ctx context.Context, sessionID, exceptAvailabilityID int64) (bool, error)
	GetLiaisonLaunchContext(ctx context.Context, userID, agentID, teamID int64) (UILiaisonLaunchContextRow, error)
}

type UIAvailabilitiesWriteRepository interface {
	HasActiveAvailability(ctx context.Context, agentID, teamID int64) (bool, error)
	GetAvailabilityForMutation(ctx context.Context, userID, availabilityID int64) (UIAvailabilityMutationRow, error)
	CreateAvailabilityTx(ctx context.Context, p CreateAvailabilityTxParams) (int64, error)
	UpdateAvailabilityTx(ctx context.Context, p UpdateAvailabilityTxParams) error
	RevokeAvailabilityTx(ctx context.Context, p RevokeAvailabilityTxParams) ([]int64, error)
	GetOpenSessionCode(ctx context.Context, sessionID int64) (string, bool, error)
}

type UIMachineLaunchScopeRepository interface {
	SetMachineLaunchesElsewhereTx(ctx context.Context, actorUserID, machineID int64, allow bool, now time.Time) (bool, error)
}
