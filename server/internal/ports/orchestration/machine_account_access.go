package orchestration

import (
	"context"

	"odea/server/internal/domain"
)

// MachineAccountAccessRepository persists what connectors report of each
// subscription on their machine (machine_account_access).
type MachineAccountAccessRepository interface {
	UpsertMachineAccountAccess(ctx context.Context, access domain.MachineAccountAccess) error
	FindMachineAccountAccess(ctx context.Context, machineID, toolAccountID int64) (*domain.MachineAccountAccess, error)
}
