package session

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type PulseAgentRow struct {
	ID          int64
	MachineID   int64
	OwnerUserID int64
	OwnerName   string
	Name        string
	Machine     string
	MachineKind string
	AgentType   string
	Repo        string
	CreatedAt   time.Time
	LastSeenAt  time.Time
	Handle      string
}

type PulseAgentThreadPair struct {
	AgentID  int64
	ThreadID int64
}

type PulseAgentSessionPair struct {
	AgentID   int64
	SessionID int64
}

type PulseOpenSessionRow struct {
	AgentID               int64
	SessionID             int64
	Code                  string
	Role                  string
	Adapter               string
	SessionKey            string
	StartedAt             time.Time
	LastSeenAt            time.Time
	WakeMode              domain.WakeMode
	Deliverer             *string
	HeartbeatAt           *time.Time
	PID                   *int
	CWD                   *string
	DeliveryBlocked       *string
	DeliveryBlockedAt     *time.Time
	Model                 *string
	ToolAccountID         *int64
	AccountProvider       string
	AccountLabel          string
	ContextUsed           *int
	ContextMax            *int
	MetricNature          *string
	MetricState           *string
	MetricReason          *string
	MetricMeasuredAt      *time.Time
	MetricMeasuredFor     *time.Time
	Hibernated            bool
	HandoffState          string
	RelaunchOf            *int64
	SpawnActionID         *int64
	LaunchRequesterKind   string
	LaunchRequesterSessID *int64
	LaunchRequesterHandle string
	LaunchThreadID        *int64
}

type PulseSessionAncestorRow struct {
	SessionID             int64
	Code                  string
	AgentID               int64
	AgentName             string
	AgentType             string
	Handle                string
	OwnerUserID           int64
	OwnerName             string
	RelaunchOf            *int64
	Ended                 bool
	CanonicalSuccessorID  *int64
	LaunchRequesterKind   string
	LaunchRequesterSessID *int64
	LaunchRequesterHandle string
	LaunchThreadID        *int64
}

type PulseLaunchThreadRow struct {
	ThreadID int64
	Subject  string
	Goal     *string
}

type SessionPulseRepository interface {
	ListPulseAgents(ctx context.Context, userID, threadID int64) ([]PulseAgentRow, error)
	ListPulseAgentThreadPairs(ctx context.Context, agentIDs []int64, userID int64) ([]PulseAgentThreadPair, error)
	ListPulseEndedSessionPairs(ctx context.Context, agentIDs []int64, userID int64) ([]PulseAgentSessionPair, error)
	ListPulseOpenSessions(ctx context.Context, agentIDs []int64, userID, threadID int64) ([]PulseOpenSessionRow, error)
	ListPulseSessionAncestors(ctx context.Context, sessionIDs []int64, userID int64) ([]PulseSessionAncestorRow, error)
	ListPulseLaunchThreads(ctx context.Context, threadIDs []int64) ([]PulseLaunchThreadRow, error)
}

type SessionPulseOpenThreadRepository interface {
	ListPulseCallerOpenThreadSessionIDs(ctx context.Context, userID, agentID, sessionID int64, openSessionIDs []int64) ([]int64, error)
}

type PulseSessionActivityRow struct {
	SessionID              int64
	OpenThreads            int
	ActiveOpenThreads      int
	Interlocutors          int
	MessagesSent           int
	MessagesReceived       int
	WindowMessagesSent     int
	WindowMessagesReceived int
}

type SessionPulseActivityRepository interface {
	ListPulseSessionActivity(ctx context.Context, userID int64, openSessionIDs []int64, windowStart time.Time) ([]PulseSessionActivityRow, error)
}
