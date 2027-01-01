package session

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type Lifecycle interface {
	CreateSession(ctx context.Context, s domain.Session) (domain.Session, error)
	FindActiveSessionByKey(ctx context.Context, machineID int64, sessionKey string) (domain.SessionDetail, error)
	UpdateSessionAttachment(ctx context.Context, sessionID int64, pid *int, cwd, repoRemote, repoRoot string, fillRole *string, now time.Time) (domain.SessionDetail, error)
	LinkResumedSession(ctx context.Context, closedID, newSessionID int64, now time.Time) error
	CloseSession(ctx context.Context, sessionID int64, reason domain.SessionEndReason, now time.Time) (domain.SessionDetail, error)
	PatchSession(ctx context.Context, sessionID int64, role *string, clearRole bool, now time.Time) (domain.SessionDetail, error)
}

type SessionBindings interface {
	GetOrCreateAgent(ctx context.Context, machineID int64, agentType, name, repo string, now time.Time) (domain.Agent, error)
	FindRoleHolder(ctx context.Context, agentID int64, role string, excludeSessionID int64) (*domain.SessionDetail, error)
	ListWaitingInvitations(ctx context.Context, agentID int64, now time.Time) ([]domain.WaitingInvitation, error)
	AcceptPendingInvitations(ctx context.Context, agentID, sessionID int64, heldThreadIDs []int64, now time.Time) (int, error)
	ResolveAndLinkRepository(ctx context.Context, ownerUserID, sessionID int64, machineName, repoRemote, repoRoot, cwd string, folder domain.ArrivalFolder) (*int64, error)
	FindOpenTerminateAction(ctx context.Context, sessionID int64) (*domain.Action, error)
}

type InstallationLookup interface {
	FindInstallationByMachineAndTool(ctx context.Context, machineID int64, tool string) (domain.Installation, error)
}

type Queries interface {
	GetSessionByID(ctx context.Context, id int64) (domain.SessionDetail, error)
	// Read-only: it changes nothing.
	FindResumableSession(ctx context.Context, agentID int64, sessionKey string) (domain.SessionDetail, error)
	ListActiveSessions(ctx context.Context, filter domain.SessionFilter) ([]domain.SessionDetail, error)
}

type SessionSecrets interface {
	// A hash is written once: a session that already has one keeps it.
	SetSecretHashIfEmpty(ctx context.Context, sessionID int64, hash domain.SessionSecretHash) (bool, error)
}
