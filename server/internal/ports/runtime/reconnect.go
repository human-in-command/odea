package runtime

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type ReconnectRepository interface {
	GetActiveReconnectStreamForMachine(ctx context.Context, machineID int64) (domain.ReconnectStream, error)
	GetReconnectStreamByID(ctx context.Context, id string) (domain.ReconnectStream, error)
	UpdateReconnectStreamStep(ctx context.Context, id string, machineID int64, step, url, userCode string, awaitingCode *bool, message string, now time.Time) (domain.ReconnectStream, error)
	UpsertToolConnection(ctx context.Context, tc domain.ToolConnection) (domain.ToolConnection, error)
	GetMachineOwnership(ctx context.Context, machineID int64) (ownerUserID int64, retired bool, err error)
}
