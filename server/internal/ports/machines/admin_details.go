package machines

import (
	"context"
	"time"
)

type AdminMachineTokenRow struct {
	MachineID  int64
	IssuedAt   time.Time
	IssuedVia  string
	LastUsedAt *time.Time
	UsesCount  int64
	LastIP     *string
}

type AdminMachineIdentityRow struct {
	MachineID         int64
	Name              string
	AgentType         string
	Repo              string
	SessionsOpen      int
	SessionsListening int
	LastSeenAt        *time.Time
}

type AdminDetails interface {
	ListActiveMachineTokens(ctx context.Context, machineIDs []int64) ([]AdminMachineTokenRow, error)
	ListMergedIntoNames(ctx context.Context, machineIDs []int64) (map[int64]string, error)
	// Listening means seen since pulseCutoff.
	ListMachineAgentIdentities(ctx context.Context, machineIDs []int64, pulseCutoff time.Time) ([]AdminMachineIdentityRow, error)
}
