package toolaccounts

import (
	"context"

	"odea/server/internal/domain"
)

type MachineAccountAccessRepository interface {
	UpsertMachineAccountAccess(ctx context.Context, access domain.MachineAccountAccess) error
	FindMachineAccountAccess(ctx context.Context, machineID, toolAccountID int64) (*domain.MachineAccountAccess, error)
}
