package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// UIOverviewThreadRow holds a visible open or recently active thread row for the Network overview.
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

// UIOverviewThreadMessageRow holds a non-system message row within the overview window.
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

// UIOverviewThreadParticipantRow pairs a thread ID with an active or hibernated participant session code.
type UIOverviewThreadParticipantRow struct {
	ThreadID    int64
	SessionCode string
	SessionID   int64
}

// UIOverviewHumanMemberRow holds a human participant row for an overview thread.
type UIOverviewHumanMemberRow struct {
	ThreadID    int64
	AgentID     int64
	Handle      string
	UserID      int64
	DisplayName string
}

// UIOverviewThreadWakeupRow holds the earliest active wakeup for an overview thread.
type UIOverviewThreadWakeupRow struct {
	At        time.Time
	Body      string
	Recurring bool
}

// UIOverviewLast3Row holds one recent non-system message row for a thread's last3 preview.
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

// UIOverviewAvailabilityRow holds an active team availability visible to the viewer.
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

// UIOverviewUserTeamRow holds a non-guest team membership of the viewer.
type UIOverviewUserTeamRow struct {
	ID              int64
	Name            string
	IsDefault       bool
	OrgID           int64
	OrgName         string
	TeamContextTags []string
}

// UIOverviewTeamMemberRow holds a member row for a shared team in the overview.
type UIOverviewTeamMemberRow struct {
	TeamID      int64
	UserID      int64
	DisplayName string
	HasMachine  bool
}

// UIOverviewOrgCountRow holds member and team counts for an organization.
type UIOverviewOrgCountRow struct {
	ID          int64
	Name        string
	MemberCount int
	TeamCount   int
}

// UIOverviewTeamRoster holds the members of the shared teams and the counts of their organizations.
type UIOverviewTeamRoster struct {
	Members []UIOverviewTeamMemberRow
	Orgs    []UIOverviewOrgCountRow
}

// UISessionThreadLink pairs a session ID with a thread ID it participates in.
type UISessionThreadLink struct {
	SessionID int64
	ThreadID  int64
}

// UIHistoryMessageRow is one message of the Network history: who wrote it, when,
// in which thread, and which of the viewer's sessions received it. No content.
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

// UIThreadSpanRow holds when a thread opened and, once closed, when it closed.
type UIThreadSpanRow struct {
	ThreadID int64
	OpenedAt time.Time
	ClosedAt *time.Time
}

// UIContextPointRow is the last prompt size one session measured in one step of the grid.
type UIContextPointRow struct {
	SessionID   int64
	SessionCode string
	Slot        int
	Tokens      int64
}

// UIOverviewThreadsRepository reads thread and message batch projections for the Network overview.
type UIOverviewThreadsRepository interface {
	ListOverviewThreads(ctx context.Context, userID int64, windowStart time.Time, allTime bool) ([]UIOverviewThreadRow, error)
	ListOverviewThreadMessages(ctx context.Context, threadIDs []int64, windowStart time.Time) ([]UIOverviewThreadMessageRow, error)
	ListOverviewThreadLast3(ctx context.Context, threadIDs []int64) ([]UIOverviewLast3Row, error)
	ListMessageHistory(ctx context.Context, userID int64, since, until time.Time, limit int) ([]UIHistoryMessageRow, error)
	ListThreadSpans(ctx context.Context, userID int64, since, until time.Time, limit int) ([]UIThreadSpanRow, error)
	ListContextPoints(ctx context.Context, userID int64, from, until time.Time, step time.Duration) ([]UIContextPointRow, error)
}

// UIOverviewThreadMeta bundles, by thread ID, the per-thread overview reads that
// are not messages: message totals, open or hibernated session participants,
// human members, next active wakeup and active guest count (#1435).
type UIOverviewThreadMeta struct {
	Totals       map[int64]int
	Participants []UIOverviewThreadParticipantRow
	HumanMembers []UIOverviewHumanMemberRow
	Wakeups      map[int64]UIOverviewThreadWakeupRow
	GuestCounts  map[int64]int
}

// UIOverviewThreadMembersRepository reads thread participant, wakeup, and guest count projections for the Network overview.
type UIOverviewThreadMembersRepository interface {
	LoadOverviewThreadMeta(ctx context.Context, threadIDs []int64) (UIOverviewThreadMeta, error)
}

// UIOverviewSharingRepository reads team sharing and session-thread participation data for overview and pulse.
type UIOverviewSharingRepository interface {
	ListOverviewAvailabilities(ctx context.Context, userID int64, now time.Time) ([]UIOverviewAvailabilityRow, error)
	ListOverviewUserTeams(ctx context.Context, userID int64) ([]UIOverviewUserTeamRow, error)
	LoadOverviewTeamRoster(ctx context.Context, teamIDs, orgIDs []int64) (UIOverviewTeamRoster, error)
	ListSessionThreadLinks(ctx context.Context, sessionIDs []int64) ([]UISessionThreadLink, error)
}
