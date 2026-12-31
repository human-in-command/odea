package orchestration

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// ToolConnectionRepository persists tool connections and machine ownership lookups.
type ToolConnectionRepository interface {
	UpsertToolConnection(ctx context.Context, tc domain.ToolConnection) (domain.ToolConnection, error)
	ListToolConnectionsByMachine(ctx context.Context, machineID int64) ([]domain.ToolConnection, error)
	GetMachineOwnership(ctx context.Context, machineID int64) (ownerUserID int64, retired bool, err error)
}

// MachineTokenRepository manages machine token lookup and rotation.
type MachineTokenRepository interface {
	GetActiveMachineToken(ctx context.Context, machineID int64) (domain.MachineToken, error)
	GetMachineTokenByHash(ctx context.Context, machineID int64, tokenHash string) (domain.MachineToken, error)
	RotateMachineToken(ctx context.Context, machineID, tokenID int64, newTokenHash string, now time.Time) (domain.MachineToken, error)
}
