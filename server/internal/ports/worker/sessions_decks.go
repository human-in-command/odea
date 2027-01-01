package worker

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type ThreadlessSession struct {
	SessionID             int64
	AgentID               int64
	AgentName             string
	MachineID             int64
	MachineName           string
	Code                  string
	Role                  string
	Adapter               string
	AgentType             string
	SessionKey            string
	PID                   *int
	CWD                   string
	WithoutThreadWarnedAt *time.Time
	LastActivityAt        *time.Time
	StartedAt             time.Time
	LaunchOriginThreadID  *int64
	HasOpenTerminate      bool
	HasActiveHandoff      bool
	IsLiaison             bool
	Sleeping              bool
}

type SilentLaunch struct {
	ActionID       int64
	OriginThreadID *int64
	MachineName    string
	Parameters     []byte
	FinishedAt     time.Time
}

type PendingFiling struct {
	UserID       int64
	UserName     string
	DeckID       int64
	DeckTitle    string
	DeckAudience string
	// Nil when no session did.
	CreatedSession *int64
	ThreadID       int64
	ThreadSubject  string
	ThreadState    string
	FiledAt        time.Time
	FiledComment   string
}

type ThreadlessSessionRepository interface {
	ListThreadlessSessions(ctx context.Context) ([]ThreadlessSession, error)
	SetSessionWithoutThreadWarnedAt(ctx context.Context, sessionID int64, now time.Time) (bool, error)
	ClearSessionWithoutThreadWarnedAt(ctx context.Context, sessionID int64) error
	ClearWithoutThreadWarnedForActiveThreadSessions(ctx context.Context) error
}

type SilentLaunchRepository interface {
	ListSilentLaunches(ctx context.Context, olderThan, newerThan time.Time) ([]SilentLaunch, error)
	MarkSilentLaunchReported(ctx context.Context, actionID int64, now time.Time) (bool, error)
}

type DeckFilingRepository interface {
	DoneSessionChain(ctx context.Context, sessionID int64) ([]domain.SessionChainLink, error)
	ListPendingFilings(ctx context.Context, olderThan time.Time) ([]PendingFiling, error)
	MarkFilingsSignalled(ctx context.Context, userID int64, deckIDs []int64, now time.Time) error
}
