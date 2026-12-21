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

// ReconnectRepository persists OAuth reconnect streams.
type ReconnectRepository interface {
	UpsertReconnectStream(ctx context.Context, rs domain.ReconnectStream) (domain.ReconnectStream, error)
	GetActiveReconnectStreamForMachine(ctx context.Context, machineID int64) (domain.ReconnectStream, error)
	GetReconnectStreamByID(ctx context.Context, id string) (domain.ReconnectStream, error)
	UpdateReconnectStreamStep(ctx context.Context, id string, machineID int64, step, url, userCode string, awaitingCode *bool, message string, now time.Time) (domain.ReconnectStream, error)
}

// MachineTokenRepository manages machine token lookup and rotation.
type MachineTokenRepository interface {
	GetActiveMachineToken(ctx context.Context, machineID int64) (domain.MachineToken, error)
	GetMachineTokenByHash(ctx context.Context, machineID int64, tokenHash string) (domain.MachineToken, error)
	RotateMachineToken(ctx context.Context, machineID, tokenID int64, newTokenHash string, now time.Time) (domain.MachineToken, error)
}
