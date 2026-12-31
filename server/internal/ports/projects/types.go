package projects

import (
	"time"

	"odea/server/internal/domain"
)

type ThreadScopeInfo struct {
	ThreadID    int64
	Scope       string
	OwnerUserID *int64
	State       string
}

type ThreadParticipantRepoInfo struct {
	AgentID             int64
	AgentType           string
	Repo                string
	OwnerUserID         *int64
	SessionID           *int64
	SessionRepoID       *int64
	SessionCWD          string
	MachineID           int64
	SessionRepoRoot     string
	SessionRepoRemote   string
	AddedByType         string
	ThreadCreatedByType string
}

type SessionRepoContext struct {
	CWD          string
	RepoRoot     string
	RepositoryID *int64
}

type ActiveGatewayInfo struct {
	ID        int64
	CreatedBy string
}

type ActiveAgentRow struct {
	AgentID      int64
	Name         string
	Handle       string
	Machine      string
	AgentType    string
	SessionCount int
	LastSeenAt   time.Time
}

type RepositoryMandateHistoryRow struct {
	ID         int64
	Scope      string
	Exceptions string
	GrantedAt  time.Time
	GrantedBy  string
	RevokedAt  *time.Time
	RevokedBy  *string
}

type RepositoryMergedSourceRow struct {
	SourceRepoID int64
	MergeID      int64
	DisplayName  string
	CanonicalKey string
	MergedAt     time.Time
	MergedBy     string
}

type SheetVersionAuthorsRow struct {
	AuthorAgentID   *int64
	AuthorSessionID *int64
	AuthorMachine   *string
}

type ProjectMachineRow struct {
	ID   int64
	Name string
	Kind string
	Live domain.MachineLiveness
}

type ForYouOpenAlertRow struct {
	Alert         domain.RepositoryAlert
	RepositoryKey string
	DisplayName   string
	BaseAuthor    *string
	NewAuthor     *string
}
