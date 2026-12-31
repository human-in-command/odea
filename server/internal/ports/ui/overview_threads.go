package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type UIOverviewThreadRow struct {
	ID              int64
	Subject         string
	State           domain.ThreadState
	Type            string
	LastActivityAt  time.Time
	Scope           string
	TeamID          *int64
	TeamVisibility  string
	TeamName        string
	OrgName         string
	TeamContextTags []string
}

type UIOverviewThreadMessageRow struct {
	ThreadID         int64
	CreatedAt        time.Time
	SessionCode      string
	AuthorAgentID    *int64
	AgentType        string
	AgentName        string
	MachineName      string
	OwnerUserID      int64
	OwnerDisplayName string
	SessionID        int64
}

type UIOverviewThreadParticipantRow struct {
	ThreadID    int64
	SessionCode string
	SessionID   int64
}

type UIOverviewHumanMemberRow struct {
	ThreadID    int64
	AgentID     int64
	Handle      string
	UserID      int64
	DisplayName string
}

type UIOverviewThreadWakeupRow struct {
	At        time.Time
	Body      string
	Recurring bool
}

type UIOverviewLast3Row struct {
	ThreadID        int64
	MessageID       int64
	AuthorCode      *string
	AgentID         int64
	AuthorName      string
	AuthorOwner     int64
	AgentType       string
	CreatedAt       time.Time
	Summary         string
	Excerpt         string
	AuthorSessionID int64
}

type UIOverviewAvailabilityRow struct {
	ID               int64
	AgentID          int64
	AgentName        string
	AgentType        string
	OwnerUserID      int64
	OwnerDisplayName string
	TeamID           int64
	TeamName         string
	OrgID            int64
	OrgName          string
	Direction        string
	ExpiresAt        *time.Time
	LiaisonSessionID *int64
	LiaisonCode      *string
	LiaisonRole      string
	LiaisonEndedAt   *time.Time
	TeamContextTags  []string
}

type UIOverviewUserTeamRow struct {
	ID              int64
	Name            string
	IsDefault       bool
	OrgID           int64
	OrgName         string
	TeamContextTags []string
}

type UIOverviewTeamMemberRow struct {
	TeamID      int64
	UserID      int64
	DisplayName string
	HasMachine  bool
}

type UIOverviewOrgCountRow struct {
	ID          int64
	Name        string
	MemberCount int
	TeamCount   int
}

type UIOverviewTeamRoster struct {
	Members []UIOverviewTeamMemberRow
	Orgs    []UIOverviewOrgCountRow
}

type UISessionThreadLink struct {
	SessionID int64
	ThreadID  int64
}

// Carries no message content.
type UIHistoryMessageRow struct {
	ID               int64
	ThreadID         int64
	CreatedAt        time.Time
	AuthorCode       string
	AuthorHuman      bool
	AuthorGuest      bool
	AuthorOwnerID    int64
	ReaderCodes      []string
	AuthorSessionID  int64
	ReaderSessionIDs []int64
}

type UIThreadSpanRow struct {
	ThreadID int64
	OpenedAt time.Time
	ClosedAt *time.Time
}

type UIContextPointRow struct {
	SessionID   int64
	SessionCode string
	Slot        int
	Tokens      int64
}

type UIOverviewThreadsRepository interface {
	ListOverviewThreads(ctx context.Context, userID int64, windowStart time.Time, allTime bool) ([]UIOverviewThreadRow, error)
	ListOverviewThreadMessages(ctx context.Context, threadIDs []int64, windowStart time.Time) ([]UIOverviewThreadMessageRow, error)
	ListOverviewThreadLast3(ctx context.Context, threadIDs []int64) ([]UIOverviewLast3Row, error)
	ListMessageHistory(ctx context.Context, userID int64, since, until time.Time, limit int) ([]UIHistoryMessageRow, error)
	ListThreadSpans(ctx context.Context, userID int64, since, until time.Time, limit int) ([]UIThreadSpanRow, error)
	ListContextPoints(ctx context.Context, userID int64, from, until time.Time, step time.Duration) ([]UIContextPointRow, error)
}

// Batches the per-thread overview reads that are not messages (#1435).
type UIOverviewThreadMeta struct {
	Totals       map[int64]int
	Participants []UIOverviewThreadParticipantRow
	HumanMembers []UIOverviewHumanMemberRow
	Wakeups      map[int64]UIOverviewThreadWakeupRow
	GuestCounts  map[int64]int
}

type UIOverviewThreadMembersRepository interface {
	LoadOverviewThreadMeta(ctx context.Context, threadIDs []int64) (UIOverviewThreadMeta, error)
}

type UIOverviewSharingRepository interface {
	ListOverviewAvailabilities(ctx context.Context, userID int64, now time.Time) ([]UIOverviewAvailabilityRow, error)
	ListOverviewUserTeams(ctx context.Context, userID int64) ([]UIOverviewUserTeamRow, error)
	LoadOverviewTeamRoster(ctx context.Context, teamIDs, orgIDs []int64) (UIOverviewTeamRoster, error)
	ListSessionThreadLinks(ctx context.Context, sessionIDs []int64) ([]UISessionThreadLink, error)
}
