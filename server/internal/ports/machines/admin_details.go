package machines

import (
	"context"
	"time"
)

// AdminMachineTokenRow is the active token of a machine.
type AdminMachineTokenRow struct {
	MachineID  int64
	IssuedAt   time.Time
	IssuedVia  string
	LastUsedAt *time.Time
	UsesCount  int64
	LastIP     *string
}

// AdminMachineIdentityRow is one non-human agent of a machine with its open sessions.
type AdminMachineIdentityRow struct {
	MachineID         int64
	Name              string
	AgentType         string
	Repo              string
	SessionsOpen      int
	SessionsListening int
	LastSeenAt        *time.Time
}

// AdminDetails reads what the admin machine inventory adds to a machine.
type AdminDetails interface {
	ListActiveMachineTokens(ctx context.Context, machineIDs []int64) ([]AdminMachineTokenRow, error)
	// ListMergedIntoNames returns, per merged machine, the name of the machine it was merged into.
	ListMergedIntoNames(ctx context.Context, machineIDs []int64) (map[int64]string, error)
	// ListMachineAgentIdentities lists the non-human agents of the machines; listening means seen since pulseCutoff.
	ListMachineAgentIdentities(ctx context.Context, machineIDs []int64, pulseCutoff time.Time) ([]AdminMachineIdentityRow, error)
}
