package session

import (
	"context"
	"time"
)

// ConnectorSessionMeta is what a connector session list adds to a session.
type ConnectorSessionMeta struct {
	SessionID  int64
	Deliverer  *string
	MeasuredAt *time.Time
}

// MachineDeclaredModelsRow holds the raw models JSON an installation declares, with its machine.
type MachineDeclaredModelsRow struct {
	MachineID int64
	Tool      string
	ModelsRaw []byte
}

// ConnectorSessionMetaRepository reads what the session lists add to their sessions: the
// deliverer and last measure of sessions, and the models their installations declare.
type ConnectorSessionMetaRepository interface {
	ListConnectorSessionMeta(ctx context.Context, sessionIDs []int64) ([]ConnectorSessionMeta, error)
	// ListInstallationsDeclaredModels returns the lowercase tool and raw models JSON of the
	// installations of the machines that declare models.
	ListInstallationsDeclaredModels(ctx context.Context, machineIDs []int64) ([]MachineDeclaredModelsRow, error)
}
