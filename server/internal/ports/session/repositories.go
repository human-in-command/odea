package session

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// Lifecycle manages session lifecycle transitions.
type Lifecycle interface {
	CreateSession(ctx context.Context, s domain.Session) (domain.Session, error)
	FindActiveSessionByKey(ctx context.Context, machineID int64, sessionKey string) (domain.SessionDetail, error)
	UpdateSessionAttachment(ctx context.Context, sessionID int64, pid *int, cwd, repoRemote, repoRoot string, fillRole *string, now time.Time) (domain.SessionDetail, error)
	// LinkResumedSession makes newSessionID the continuation of the closed
	// session closedID: lineage, reading cursors, account and model.
	LinkResumedSession(ctx context.Context, closedID, newSessionID int64, now time.Time) error
	CloseSession(ctx context.Context, sessionID int64, reason domain.SessionEndReason, now time.Time) (domain.SessionDetail, error)
	PatchSession(ctx context.Context, sessionID int64, role *string, clearRole bool, now time.Time) (domain.SessionDetail, error)
}

// SessionBindings resolves what a session is bound to: its agent, role,
// invitations, repository and pending termination.
type SessionBindings interface {
	GetOrCreateAgent(ctx context.Context, machineID int64, agentType, name, repo string, now time.Time) (domain.Agent, error)
	FindRoleHolder(ctx context.Context, agentID int64, role string, excludeSessionID int64) (*domain.SessionDetail, error)
	AcceptPendingInvitations(ctx context.Context, agentID, sessionID int64, now time.Time) (int, error)
	ResolveAndLinkRepository(ctx context.Context, ownerUserID, sessionID int64, machineName, repoRemote, repoRoot, cwd string, folder domain.ArrivalFolder) (*int64, error)
	FindOpenTerminateAction(ctx context.Context, sessionID int64) (*domain.Action, error)
}

// InstallationLookup reads a machine's tool installation and its bound accounts.
type InstallationLookup interface {
	FindInstallationByMachineAndTool(ctx context.Context, machineID int64, tool string) (domain.Installation, error)
}

// Queries reads durable session details and active session lists.
type Queries interface {
	GetSessionByID(ctx context.Context, id int64) (domain.SessionDetail, error)
	// FindResumableSession returns the last closed session of the agent for
	// sessionKey that a new session may continue, or domain.ErrNotFound. It
	// changes nothing.
	FindResumableSession(ctx context.Context, agentID int64, sessionKey string) (domain.SessionDetail, error)
	ListActiveSessions(ctx context.Context, filter domain.SessionFilter) ([]domain.SessionDetail, error)
}

// SessionSecrets stores the hash of a session's secret.
type SessionSecrets interface {
	// SetSecretHashIfEmpty writes hash when the session has none yet and
	// reports true. A session that already has a hash keeps it and reports
	// false. A missing session is domain.ErrNotFound.
	SetSecretHashIfEmpty(ctx context.Context, sessionID int64, hash domain.SessionSecretHash) (bool, error)
}
