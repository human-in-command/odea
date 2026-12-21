package worker

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// ThreadlessSession holds a spawned session with no open threads, either
// open or asleep in a warm hibernation.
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
	// Sleeping is set when the session went to sleep in a warm hibernation:
	// ended, holding a hibernated handoff, no process runs for it.
	Sleeping bool
}

// SilentLaunch holds a completed spawn action with no attached session.
type SilentLaunch struct {
	ActionID       int64
	OriginThreadID *int64
	MachineName    string
	Parameters     []byte
	FinishedAt     time.Time
}

// PendingFiling holds a filed deck_read awaiting its grouped breadcrumb.
type PendingFiling struct {
	UserID       int64
	UserName     string
	DeckID       int64
	DeckTitle    string
	DeckAudience string
	// CreatedSession deposited the deck; nil when no session did.
	CreatedSession *int64
	ThreadID       int64
	ThreadSubject  string
	ThreadState    string
	FiledAt        time.Time
	FiledComment   string
}

// ThreadlessSessionRepository manages warning timestamps for threadless sessions.
type ThreadlessSessionRepository interface {
	ListThreadlessSessions(ctx context.Context) ([]ThreadlessSession, error)
	SetSessionWithoutThreadWarnedAt(ctx context.Context, sessionID int64, now time.Time) (bool, error)
	ClearSessionWithoutThreadWarnedAt(ctx context.Context, sessionID int64) error
	ClearWithoutThreadWarnedForActiveThreadSessions(ctx context.Context) error
}

// SilentLaunchRepository queries and marks completed spawns without a declared session.
type SilentLaunchRepository interface {
	ListSilentLaunches(ctx context.Context, olderThan, newerThan time.Time) ([]SilentLaunch, error)
	MarkSilentLaunchReported(ctx context.Context, actionID int64, now time.Time) (bool, error)
}

// DeckFilingRepository loads pending deck filings and session handoff chains.
type DeckFilingRepository interface {
	DoneSessionChain(ctx context.Context, sessionID int64) ([]domain.SessionChainLink, error)
	ListPendingFilings(ctx context.Context, olderThan time.Time) ([]PendingFiling, error)
	MarkFilingsSignalled(ctx context.Context, userID int64, deckIDs []int64, now time.Time) error
}
