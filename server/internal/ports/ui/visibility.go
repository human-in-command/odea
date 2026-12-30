package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// UITeamThreadRef is a non-archived thread of a team.
type UITeamThreadRef struct {
	TeamID   int64
	ThreadID int64
}

// UITeamAvailabilityRef is an availability of one of the viewer's own agents in a team,
// with the repository name and machine its agent works on.
type UITeamAvailabilityRef struct {
	TeamID    int64
	Repo      string
	MachineID int64
}

// UITextRefTargets are the ids a text mentions, to resolve in one batch.
type UITextRefTargets struct {
	ThreadIDs   []int64
	MessageIDs  []int64
	DocumentIDs []int64
}

// UITextRefRow is one reference target the viewer may see.
type UITextRefRow struct {
	Kind             string
	ID               int64
	ThreadID         int64
	Title            string
	ThreadTitle      string
	AuthorName       string
	AgentType        string
	OwnerUserID      int64
	OwnerDisplayName string
	CreatedAt        *time.Time
}

// UIBreadcrumbRow is one breadcrumb addressed to the caller.
type UIBreadcrumbRow struct {
	ID          int64
	Kind        domain.BreadcrumbKind
	Line        string
	ThreadID    *int64
	CreatedAt   time.Time
	FromAgentID *int64
	FromName    *string
	FromMachine *string
}

// UIBreadcrumbQuery says whose breadcrumbs to read: a session's agent (ForSession) or the
// human agent of a user.
type UIBreadcrumbQuery struct {
	ForSession bool
	AgentID    int64
	SessionID  int64
	UserID     int64
	AfterID    int64
	Limit      int
}

// UITeamVisibilityRepository reads the viewer's teams, their threads, thread team names,
// and agent availability references.
type UITeamVisibilityRepository interface {
	ListUserTeamIDs(ctx context.Context, userID int64) ([]int64, error)
	ListTeamThreadRefs(ctx context.Context, teamIDs []int64) ([]UITeamThreadRef, error)
	ListUserTeamAvailabilities(ctx context.Context, teamIDs []int64, userID int64) ([]UITeamAvailabilityRef, error)
	ListThreadTeamNames(ctx context.Context, threadIDs []int64) (map[int64]string, error)
	// ListAgentAvailabilityRefs returns, per agent, the "dispo:<id>" reference of its first
	// active availability in the team.
	ListAgentAvailabilityRefs(ctx context.Context, teamID int64, agentIDs []int64, now time.Time) map[int64]string
	// ListAgentAvailabilityRefsByTeams returns, per team and agent, the "dispo:<id>"
	// reference of the agent's first active availability in that team.
	ListAgentAvailabilityRefsByTeams(ctx context.Context, teamIDs []int64, agentIDs []int64, now time.Time) map[int64]map[int64]string
}

// UIVisibilityRepository resolves text reference targets, breadcrumbs, and a session's thread receipt.
type UIVisibilityRepository interface {
	ResolveTextRefs(ctx context.Context, viewerUserID int64, targets UITextRefTargets) ([]UITextRefRow, error)
	ListBreadcrumbs(ctx context.Context, q UIBreadcrumbQuery) ([]UIBreadcrumbRow, error)
	// GetSessionThreadReceipt returns what a session received of a thread, or domain.ErrNotFound.
	GetSessionThreadReceipt(ctx context.Context, sessionID, threadID int64) (int64, error)
}
