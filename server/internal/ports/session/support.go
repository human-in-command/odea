package session

import (
	"context"
	"time"
)

type GuestMessageMetaRow struct {
	ID              int64
	Kind            string
	Event           *string
	EventData       []byte
	AgentType       string
	AgentName       string
	UserDisplayName string
}

type ActiveToolOutageRow struct {
	MachineID   int64
	Tool        string
	Since       *time.Time
	UpdatedAt   time.Time
	MachineName string
}

type SessionLaunchParamsRow struct {
	SessionID  int64
	Parameters []byte
}

type CandidateOpenSessionRow struct {
	ID          int64
	Code        string
	Role        string
	AgentName   string
	MachineName string
	AgentType   string
	Repo        string
	Model       *string
	Deliverer   *string
	HeartbeatAt *time.Time
	Hibernated  bool
}

type CandidateIdleAgentRow struct {
	AgentName   string
	MachineID   int64
	MachineName string
	AgentType   string
	Repo        string
	LastSeenAt  time.Time
}

type ServedWelcomeRow struct {
	SessionID     int64
	Tool          string
	Source        string
	Body          string
	Characters    int
	Bytes         int
	MaxCharacters int
	MaxBytes      int
	IsShort       bool
	ServedAt      time.Time
}

type SessionSupportRepository interface {
	ListGuestMessageMeta(ctx context.Context, messageIDs []int64) ([]GuestMessageMetaRow, error)
	ListActiveToolOutages(ctx context.Context, machineIDs []int64) ([]ActiveToolOutageRow, error)
	ListSessionSpawnParameters(ctx context.Context, sessionIDs []int64) ([]SessionLaunchParamsRow, error)
	GetServedWelcome(ctx context.Context, sessionID int64) (ServedWelcomeRow, error)
	GetUserDisplayName(ctx context.Context, userID int64) (string, error)
}

type SessionCandidatesRepository interface {
	ListCandidateOpenSessions(ctx context.Context, ownerUserID, threadID int64) ([]CandidateOpenSessionRow, error)
	ListCandidateIdleAgents(ctx context.Context, ownerUserID, threadID int64) ([]CandidateIdleAgentRow, error)
	GetSessionOwnerUserID(ctx context.Context, sessionID int64) (int64, error)
}
