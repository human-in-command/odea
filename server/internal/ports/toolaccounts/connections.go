package toolaccounts

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type ToolConnectionRepository interface {
	UpsertToolConnection(ctx context.Context, tc domain.ToolConnection) (domain.ToolConnection, error)
}

// MachineTokenRepository manages machine token lookup and rotation.
type MachineTokenRepository interface {
	GetActiveMachineToken(ctx context.Context, machineID int64) (domain.MachineToken, error)
	GetMachineTokenByHash(ctx context.Context, machineID int64, tokenHash string) (domain.MachineToken, error)
	RotateMachineToken(ctx context.Context, machineID, tokenID int64, newTokenHash string, now time.Time) (domain.MachineToken, error)
}
