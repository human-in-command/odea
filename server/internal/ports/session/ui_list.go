package session

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type UISessionListRow struct {
	ID                 int64
	AgentID            int64
	MachineID          int64
	InstallationID     *int64
	RepositoryID       *int64
	RepoRemote         string
	RepoRoot           string
	AgentRepo          string
	Code               string
	Role               string
	Agent              string
	Handle             string
	Machine            string
	AgentType          string
	Adapter            string
	Repo               string
	CWD                string
	StartedAt          time.Time
	EndedAt            *time.Time
	EndReason          *string
	LastSeenAt         time.Time
	Model              *string
	Reasoning          *string
	ToolAccountID      *int64
	AccountProvider    string
	AccountLabel       string
	BillingTier        domain.BillingTier
	DelivBlocked       *string
	Deliverer          *string
	HeartbeatAt        *time.Time
	Caps               []byte
	InstCaps           []byte
	CtxUsed            *int
	CtxMax             *int
	TokensInput        *int64
	TokensOutput       *int64
	TokensCacheRead    *int64
	TokensCacheWrite   *int64
	TokensCacheWrite5m *int64
	TokensCacheWrite1h *int64
	TokensRequests     *int
	MNature            *string
	MState             *string
	MReason            *string
	MMeasuredAt        *time.Time
	MMeasuredFor       *time.Time
	HandoffID          *int64
	HandoffState       *string
	HandoffHasNote     *bool
	HandoffTrigger     *string
	HandoffReason      *string
	SpawnActionID      *int64
	SpawnActionType    string
	SpawnParameters    []byte
	// SecretBound reports whether a session secret hash is bound to the session.
	// Only its presence is read; the hash stays in the database layer.
	SecretBound bool
}

type AgentThreadParticipationRow struct {
	AgentID   int64
	ThreadID  int64
	Subject   string
	State     string
	SessionID *int64
}

type SessionOpenActionRow struct {
	TargetSessionID int64
	ID              int64
	Type            string
	State           string
	Parameters      []byte
	RequestedAt     time.Time
	IsFinished      bool
}

type UIInstallationRow struct {
	ID               int64
	MachineID        int64
	Tool             string
	Capabilities     []byte
	ParallelAccounts *bool
	ToolAccountID    *int64
	Accounts         []domain.InstallationAccount
}

type SessionUIListRepository interface {
	ListUISessions(ctx context.Context, ownerUserID int64) ([]UISessionListRow, error)
	ListAgentThreadParticipations(ctx context.Context, agentIDs []int64) ([]AgentThreadParticipationRow, error)
	ListUISessionLastMessages(ctx context.Context, sessionIDs []int64) (map[int64]time.Time, error)
	ListUISessionActions(ctx context.Context, sessionIDs, legacySpawnSessionIDs []int64) ([]SessionOpenActionRow, error)
	ListUIInstallations(ctx context.Context, machineIDs []int64) ([]UIInstallationRow, error)
}
