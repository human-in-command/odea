package auth

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// Users queries durable user account records.
type Users interface {
	CountUsers(ctx context.Context) (int64, error)
	GetUserByID(ctx context.Context, id int64) (domain.User, error)
	GetUserByLogin(ctx context.Context, login string) (domain.User, error)
	GetSoleActivePerson(ctx context.Context) (domain.User, error)
	UpdateUserProfile(ctx context.Context, userID int64, displayName, email *string) (domain.User, error)
}

// UserProvisioning creates the initial user account, organization, membership, and team during setup.
type UserProvisioning interface {
	CreateUser(ctx context.Context, u domain.User) (domain.User, error)
	CreateOrganization(ctx context.Context, name string) (domain.Organization, error)
	CreateMembership(ctx context.Context, orgID, userID int64, role string) error
	CreateTeam(ctx context.Context, orgID int64, name string, isDefault bool) (domain.Team, error)
	AddTeamMember(ctx context.Context, teamID, userID int64) error
	RecordAdminEntries(ctx context.Context, entries []domain.AuditLogEntry) error
}

// Sessions manages personal code factors, browser interface sessions, and UI login audit records.
type Sessions interface {
	UpsertCodeAuthFactor(ctx context.Context, userID int64, data []byte) error
	GetCodeAuthFactor(ctx context.Context, userID int64) ([]byte, error)
	CreateUISession(ctx context.Context, sess domain.UISession) error
	GetUISessionByTokenHash(ctx context.Context, tokenHash string) (domain.UISession, domain.User, error)
	DeleteUISessionByTokenHash(ctx context.Context, tokenHash string) error
	RecordUILogin(ctx context.Context, userID *int64, ok bool, ip, origin, browser, method string) error
}

// BrowserSessions keeps a person's browser sessions, in step with the personal code.
type BrowserSessions interface {
	// LockCodeAuthFactor reads the stored code factor and holds it until the
	// transaction ends.
	LockCodeAuthFactor(ctx context.Context, userID int64) ([]byte, error)
	// KeepOnlyUISession deletes every browser session of userID except the one
	// with tokenHash, and clears its short-code mark.
	KeepOnlyUISession(ctx context.Context, userID int64, tokenHash string) error
	ListBrowserSessions(ctx context.Context, userID int64, currentTokenHash string, now time.Time) ([]domain.BrowserSession, error)
	DeleteOtherBrowserSession(ctx context.Context, userID, browserID int64, currentTokenHash string) (bool, error)
	DeleteOtherBrowserSessions(ctx context.Context, userID int64, currentTokenHash string) (int64, error)
	RecordBrowserSessionUse(ctx context.Context, tokenHash string, day time.Time) error
}

// EmailAuth provides case-insensitive user lookup by email address.
type EmailAuth interface {
	GetUserByEmail(ctx context.Context, email string) (domain.User, error)
}

// MachineTokenStore verifies machine bearer tokens and token rotation overlap.
type MachineTokenStore interface {
	GetMachineByTokenHash(ctx context.Context, tokenHash string) (domain.Machine, domain.MachineToken, domain.User, error)
	TouchMachineToken(ctx context.Context, tokenID int64, ip string, now time.Time) error
	IsMachineTokenActive(ctx context.Context, machineID, tokenID int64) (bool, error)
	HasActiveMachineToken(ctx context.Context, machineID int64) (bool, error)
}

// SessionLookup resolves and touches active connector sessions during actor resolution.
type SessionLookup interface {
	ListRelaysByCode(ctx context.Context, code string) ([]domain.SessionDetail, error)
	GetSessionByID(ctx context.Context, id int64) (domain.SessionDetail, error)
	TouchSession(ctx context.Context, id int64, now time.Time) error
}

// GatewayLookup resolves external guest gateway tokens during actor resolution.
type GatewayLookup interface {
	GetGatewayByTokenHash(ctx context.Context, tokenHash string) (domain.Gateway, error)
}
