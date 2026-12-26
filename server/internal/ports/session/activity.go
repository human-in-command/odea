package session

import (
	"context"
	"time"
)

// ActivitySessionRow holds the active session, agent, machine and token fields.
type ActivitySessionRow struct {
	MachineName        string
	OwnerUserID        int64
	SessionID          int64
	Code               string
	Role               string
	AgentName          string
	AgentType          string
	Repo               string
	CapabilitiesRaw    []byte
	TokensInput        *int64
	TokensOutput       *int64
	TokensCacheRead    *int64
	TokensCacheWrite   *int64
	TokensRequestCount *int
	TokensAt           *time.Time
}

// ActivityHourSummary aggregates seconds, tokens and requests of one session.
type ActivityHourSummary struct {
	WorkingSeconds     int
	InputTokens        int64
	OutputTokens       int64
	CacheReadTokens    int64
	CacheWriteTokens   int64
	CacheWriteReported bool
	Requests           int
	RequestsReported   bool
}

// ActivityMinuteRow holds one minute-bucket row joined with session, agent,
// and machine metadata for the activity history endpoint.
type ActivityMinuteRow struct {
	SessionID        int64
	Minute           time.Time
	WorkingSeconds   int
	InputTokens      int64
	OutputTokens     int64
	CacheReadTokens  int64
	CacheWriteTokens *int64
	Requests         *int
	Code             string
	Role             string
	Ended            bool
	AgentName        string
	AgentType        string
	MachineName      string
}

// ToolTokenHour is one hour-step of input plus output tokens for one tool.
type ToolTokenHour struct {
	Tool   string
	Hour   int
	Tokens int64
}

// ToolTokenPoint is the grouped form of one ToolTokenHour.
type ToolTokenPoint struct {
	Hour   int
	Tokens int64
}

// ToolTokenTotal groups the hourly token points of one tool.
type ToolTokenTotal struct {
	Tool   string
	Points []ToolTokenPoint
}

// SessionActivityRepository loads live activity and history views.
type SessionActivityRepository interface {
	ListVisibleActivitySessions(ctx context.Context, platformAdmin bool, viewerUserID int64, machineFilter string) ([]ActivitySessionRow, error)
	ListSessionLastMessages(ctx context.Context, sessionIDs []int64, platformAdmin bool, viewerUserID int64) (map[int64]time.Time, error)
	SumSessionActivityMinutesSince(ctx context.Context, sessionIDs []int64, since time.Time) (map[int64]ActivityHourSummary, error)
	ListActivityHistoryMinutes(ctx context.Context, start, end time.Time, viewerUserID int64, machineFilter string) ([]ActivityMinuteRow, error)
	ListOwnerToolTokenHours(ctx context.Context, ownerUserID int64, start, until time.Time) ([]ToolTokenHour, error)
}
