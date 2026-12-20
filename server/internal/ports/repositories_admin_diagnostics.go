package ports

import (
	"context"
	"time"
)

// AuthRefusalRow is one aggregated authentication refusal.
type AuthRefusalRow struct {
	Reason   string
	Subject  string
	SourceIP string
	FirstAt  time.Time
	LastAt   time.Time
	Count    int
}

// WriteRefusalRow is one refused write.
type WriteRefusalRow struct {
	ID        int64
	At        time.Time
	SessionID *int64
	AgentID   *int64
	ThreadID  *int64
	Operation string
	Status    int
	Code      string
	UserAgent *string
}

// WriteRefusalFilter narrows the refused writes read: a refusal code and/or a lower bound.
type WriteRefusalFilter struct {
	Code  string
	Since *time.Time
}

// AdminRefusalsRepository reads the refusals an administrator inspects.
type AdminRefusalsRepository interface {
	// ListAuthRefusals returns a page of authentication refusals, newest first, and their total.
	ListAuthRefusals(ctx context.Context, limit, offset int) ([]AuthRefusalRow, int64, error)
	// ListWriteRefusals returns a page of refused writes, newest first, and the total matching the filter.
	ListWriteRefusals(ctx context.Context, f WriteRefusalFilter, limit, offset int) ([]WriteRefusalRow, int64, error)
	// ProbeWrite proves the database accepts writes: it inserts then deletes a marker
	// refusal in one transaction and commits.
	ProbeWrite(ctx context.Context, now time.Time) error
}

// AdminMachineTokenRow is the active token of a machine.
type AdminMachineTokenRow struct {
	MachineID  int64
	IssuedAt   time.Time
	IssuedVia  string
	LastUsedAt *time.Time
	UsesCount  int64
	LastIP     *string
}

// AdminMachineIdentityRow is one non-human agent of a machine with its open sessions.
type AdminMachineIdentityRow struct {
	MachineID         int64
	Name              string
	AgentType         string
	Repo              string
	SessionsOpen      int
	SessionsListening int
	LastSeenAt        *time.Time
}

// AdminMachineDetailsRepository reads what the admin machine inventory adds to a machine.
type AdminMachineDetailsRepository interface {
	ListActiveMachineTokens(ctx context.Context, machineIDs []int64) ([]AdminMachineTokenRow, error)
	// ListMergedIntoNames returns, per merged machine, the name of the machine it was merged into.
	ListMergedIntoNames(ctx context.Context, machineIDs []int64) (map[int64]string, error)
	// ListMachineAgentIdentities lists the non-human agents of the machines; listening means seen since pulseCutoff.
	ListMachineAgentIdentities(ctx context.Context, machineIDs []int64, pulseCutoff time.Time) ([]AdminMachineIdentityRow, error)
}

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
