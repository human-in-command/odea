package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type UITeamThreadRef struct {
	TeamID   int64
	ThreadID int64
}

type UITeamAvailabilityRef struct {
	TeamID    int64
	Repo      string
	MachineID int64
}

type UITextRefTargets struct {
	ThreadIDs   []int64
	MessageIDs  []int64
	DocumentIDs []int64
}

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

type UIBreadcrumbQuery struct {
	ForSession bool
	AgentID    int64
	SessionID  int64
	UserID     int64
	AfterID    int64
	Limit      int
}

type UITeamVisibilityRepository interface {
	ListUserTeamIDs(ctx context.Context, userID int64) ([]int64, error)
	ListTeamThreadRefs(ctx context.Context, teamIDs []int64) ([]UITeamThreadRef, error)
	ListUserTeamAvailabilities(ctx context.Context, teamIDs []int64, userID int64) ([]UITeamAvailabilityRef, error)
	ListThreadTeamNames(ctx context.Context, threadIDs []int64) (map[int64]string, error)
	// Per agent, the 'dispo:<id>' reference of its first active availability in the team.
	ListAgentAvailabilityRefs(ctx context.Context, teamID int64, agentIDs []int64, now time.Time) map[int64]string
	ListAgentAvailabilityRefsByTeams(ctx context.Context, teamIDs []int64, agentIDs []int64, now time.Time) map[int64]map[int64]string
}

type UIVisibilityRepository interface {
	ResolveTextRefs(ctx context.Context, viewerUserID int64, targets UITextRefTargets) ([]UITextRefRow, error)
	ListBreadcrumbs(ctx context.Context, q UIBreadcrumbQuery) ([]UIBreadcrumbRow, error)
	GetSessionThreadReceipt(ctx context.Context, sessionID, threadID int64) (int64, error)
}
