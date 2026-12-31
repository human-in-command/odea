package toolaccounts

import (
	"context"
)

type RoutingRepository interface {
	// A nil system keeps the stored one.
	UpdateMachineDeclaration(ctx context.Context, machineID int64, capabilities, system []byte) error
}
