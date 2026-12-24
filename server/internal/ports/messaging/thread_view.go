package messaging

import (
	"context"
	"time"
)

// AnnouncementRow is an announcement read from the database with its current taker.
type AnnouncementRow struct {
	MsgID          int64
	TeamID         int64
	TeamName       string
	TakenByAgent   *int64
	TakenBySession *int64
	TakenAt        *time.Time
}

// ThreadTeamMeta holds team and organization metadata for a thread list or detail view.
type ThreadTeamMeta struct {
	ID          int64
	Name        string
	OrgID       int64
	OrgName     string
	ContextTags []string
}

// RawThreadWakeup is a wakeup row as read from the database with setter identity.
type RawThreadWakeup struct {
	Number             int64
	ThreadID           int64
	SetByAgentID       int64
	SetByOwnerID       int64
	Body               string
	State              string
	Days               string
	SetByName          string
	SetByMachine       string
	SetByType          string
	SetByOwnerName     string
	SetBySess          string
	FirstAt            time.Time
	EndsAt             time.Time
	SetAt              time.Time
	IntervalSec        *int
	LastDeliveredCount *int
	NextAt             *time.Time
	LastAt             *time.Time
	FinishedAt         *time.Time
	FireCount          int
	EndReason          *string
}

// ThreadViewRepository loads thread view metadata (announcements, teams,
// session names, and wakeups).
type ThreadViewRepository interface {
	ListAnnouncementsForMessages(ctx context.Context, msgIDs []int64) ([]AnnouncementRow, error)
	LookupThreadTeams(ctx context.Context, teamIDs []int64) (map[int64]ThreadTeamMeta, error)
	ListThreadSessionNames(ctx context.Context, threadID int64, codes []string) (map[string]string, error)
	ListThreadWakeupsRaw(ctx context.Context, threadID int64) ([]RawThreadWakeup, error)
}
