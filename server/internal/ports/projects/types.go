package projects

import (
	"time"

	"odea/server/internal/domain"
)

// ThreadScopeInfo carries minimal thread metadata for sheet visibility checks.
type ThreadScopeInfo struct {
	ThreadID    int64
	Scope       string
	OwnerUserID *int64
	State       string
}

// ThreadParticipantRepoInfo carries participant metadata needed to resolve
// which owner repositories are represented in a thread.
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

// SessionRepoContext carries where a session works: its directory, its main git root
// (differs from the directory inside a worktree) and the repository it resolved to.
type SessionRepoContext struct {
	CWD          string
	RepoRoot     string
	RepositoryID *int64
}

// ActiveGatewayInfo summarizes an active, non-revoked guest gateway on a thread.
type ActiveGatewayInfo struct {
	ID        int64
	CreatedBy string
}

// ActiveAgentRow holds an active agent summary associated with a project repository.
type ActiveAgentRow struct {
	AgentID      int64
	Name         string
	Handle       string
	Machine      string
	AgentType    string
	SessionCount int
	LastSeenAt   time.Time
}

// RepositoryMandateHistoryRow holds a single mandate history record for a repository.
type RepositoryMandateHistoryRow struct {
	ID         int64
	Scope      string
	Exceptions string
	GrantedAt  time.Time
	GrantedBy  string
	RevokedAt  *time.Time
	RevokedBy  *string
}

// RepositoryMergedSourceRow holds a merged source repository entry for a target repository.
type RepositoryMergedSourceRow struct {
	SourceRepoID int64
	MergeID      int64
	DisplayName  string
	CanonicalKey string
	MergedAt     time.Time
	MergedBy     string
}

// SheetVersionAuthorsRow holds the optional author attribution columns of a sheet version.
type SheetVersionAuthorsRow struct {
	AuthorAgentID   *int64
	AuthorSessionID *int64
	AuthorMachine   *string
}

// ForgeAliasRow holds a forge host alias owned by a user.
type ForgeAliasRow struct {
	ID            int64
	AliasHost     string
	CanonicalHost string
	CreatedAt     time.Time
	CreatedBy     string
}

// ProjectMachineRow holds a non-retired machine with its connector and session liveness timestamps.
type ProjectMachineRow struct {
	ID   int64
	Name string
	Kind string
	Live domain.MachineLiveness
}

// ForYouOpenAlertRow holds an open sheet alert joined with its unmerged
// repository and optional base/new sheet version author labels.
type ForYouOpenAlertRow struct {
	Alert         domain.RepositoryAlert
	RepositoryKey string
	DisplayName   string
	BaseAuthor    *string
	NewAuthor     *string
}
