package ports

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// SessionRepository manages agents and active sessions.
type SessionRepository interface {
	AgentNewsRepository
	WelcomeRepository
	ThreadZDRRepository
	SessionCapabilitiesRepository
	SessionActivityRepository
	SessionUsageRepository
	SessionUsageBatchRepository
	SessionPulseRepository
	SessionUIListRepository
	ConnectorSessionMetaRepository
	SessionSupportRepository
	GetOrCreateAgent(ctx context.Context, machineID int64, agentType, name, repo string, now time.Time) (domain.Agent, error)
	CreateSession(ctx context.Context, s domain.Session) (domain.Session, error)
	GetSessionByID(ctx context.Context, id int64) (domain.SessionDetail, error)
	GetSessionByCode(ctx context.Context, code string) (domain.SessionDetail, error)
	FindActiveSessionByKey(ctx context.Context, machineID int64, sessionKey string) (domain.SessionDetail, error)
	FindRoleHolder(ctx context.Context, agentID int64, role string, excludeSessionID int64) (*domain.SessionDetail, error)
	UpdateSessionAttachment(ctx context.Context, sessionID int64, pid *int, cwd, repoRemote, repoRoot string, fillRole *string, now time.Time) (domain.SessionDetail, error)
	ResumeClosedSessionByKey(ctx context.Context, agentID int64, sessionKey string, newSessionID int64, now time.Time) (*domain.SessionDetail, error)
	AcceptPendingInvitations(ctx context.Context, agentID, sessionID int64, now time.Time) (int, error)
	ResolveAndLinkRepository(ctx context.Context, ownerUserID, sessionID int64, machineName, repoRemote, repoRoot, cwd string) (*int64, error)
	TouchSession(ctx context.Context, id int64, now time.Time) error
	ListActiveSessions(ctx context.Context, filter domain.SessionFilter) ([]domain.SessionDetail, error)
	CloseSession(ctx context.Context, sessionID int64, reason domain.SessionEndReason, now time.Time) (domain.SessionDetail, error)
	FindOpenTerminateAction(ctx context.Context, sessionID int64) (*domain.Action, error)
	ReplaceHibernatedEndReason(ctx context.Context, sessionID int64, reason domain.SessionEndReason) error
	PatchSession(ctx context.Context, sessionID int64, role *string, clearRole bool, now time.Time) (domain.SessionDetail, error)
	UpdateSessionReasoning(ctx context.Context, sessionID int64, reasoning string, now time.Time) error
	SetSessionTaskContract(ctx context.Context, sessionID int64, contractJSON []byte) error
}

// GatewayRepository looks up external guest gateway credentials.
type GatewayRepository interface {
	GetGatewayByTokenHash(ctx context.Context, tokenHash string) (domain.Gateway, error)
}
