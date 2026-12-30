package session

import (
	"context"
	"time"
)

type ConnectorSessionMeta struct {
	SessionID  int64
	Deliverer  *string
	MeasuredAt *time.Time
}

type MachineDeclaredModelsRow struct {
	MachineID int64
	Tool      string
	ModelsRaw []byte
}

type ConnectorSessionMetaRepository interface {
	ListConnectorSessionMeta(ctx context.Context, sessionIDs []int64) ([]ConnectorSessionMeta, error)
	ListInstallationsDeclaredModels(ctx context.Context, machineIDs []int64) ([]MachineDeclaredModelsRow, error)
}
