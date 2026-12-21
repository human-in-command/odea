package ports

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// MachineTokenOverlapChecker verifies whether a machine or a specific successor
// token is still active during bearer token rotation overlap checks.
type MachineTokenOverlapChecker interface {
	IsMachineTokenActive(ctx context.Context, machineID, tokenID int64) (bool, error)
	HasActiveMachineToken(ctx context.Context, machineID int64) (bool, error)
}

// EnrollmentApprovalRepository extends MachineRepository with guarded
// enrollment approval and token replacement lifecycle operations.
type EnrollmentApprovalRepository interface {
	ApproveEnrollmentWithOptions(ctx context.Context, id, ownerUserID int64, machineName string, replaceActive bool, decidedBy string, now time.Time) (domain.Enrollment, error)
	HasActiveMachineToken(ctx context.Context, machineID int64) (bool, error)
	EndMachineSessions(ctx context.Context, machineID int64, reason domain.SessionEndReason, now time.Time) (int64, error)
	LockMachineReturn(ctx context.Context, machineID int64) (domain.MachineReturn, error)
	BringMachineBack(ctx context.Context, machineID int64, now time.Time) error
}

// MachineLifecycleRepository extends MachineRepository with machine lookup and
// open-session termination for revocation, withdrawal, and merge operations.
type MachineLifecycleRepository interface {
	GetMachineByID(ctx context.Context, id int64) (domain.Machine, error)
	EndMachineSessions(ctx context.Context, machineID int64, reason domain.SessionEndReason, now time.Time) (int64, error)
}

// MachineRepository manages machines, device-flow enrollments, and machine tokens.
type MachineRepository interface {
	MachineTokenOverlapChecker
	EnrollmentApprovalRepository
	InstallationEnrollmentRepository
	MachineOverviewRepository
	AdminMachineDetailsRepository
	RepoApprovalRepository
	GetMachineByTokenHash(ctx context.Context, tokenHash string) (domain.Machine, domain.MachineToken, domain.User, error)
	TouchMachineToken(ctx context.Context, tokenID int64, ip string, now time.Time) error
	GetMachineByOwnerAndName(ctx context.Context, ownerUserID int64, name string) (domain.Machine, error)
	CreateMachine(ctx context.Context, m domain.Machine) (domain.Machine, error)
	ListMachines(ctx context.Context, ownerUserID int64, includeRetired bool) ([]domain.Machine, error)

	CreateEnrollment(ctx context.Context, e domain.Enrollment) (domain.Enrollment, error)
	GetEnrollmentByUserCode(ctx context.Context, userCode string) (domain.Enrollment, error)
	GetEnrollmentByDeviceCodeHash(ctx context.Context, deviceCodeHash string) (domain.Enrollment, error)
	ApproveEnrollment(ctx context.Context, id int64, ownerUserID int64, decidedBy string, now time.Time) (domain.Enrollment, error)
	DenyEnrollment(ctx context.Context, id int64, decidedBy, note string, now time.Time) (domain.Enrollment, error)
	MarkEnrollmentDelivered(ctx context.Context, id int64, now time.Time) error
	TouchEnrollmentPoll(ctx context.Context, id int64, now time.Time) error

	RevokeActiveMachineTokens(ctx context.Context, machineID int64, revokedBy, reason string, now time.Time) error
	CreateMachineToken(ctx context.Context, t domain.MachineToken) (domain.MachineToken, error)
}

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
