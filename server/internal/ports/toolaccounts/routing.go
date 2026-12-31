package toolaccounts

import (
	"context"
)

type RoutingRepository interface {
	// UpdateMachineDeclaration replaces a machine's declared capabilities; system is kept
	// when nil.
	UpdateMachineDeclaration(ctx context.Context, machineID int64, capabilities, system []byte) error
}
