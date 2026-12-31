package worker

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// FreshnessThread holds a thread eligible for cold-closing or archiving.
type FreshnessThread struct {
	ID             int64
	State          string
	OwnerUserID    *int64
	TeamID         *int64
	LastActivityAt time.Time
	ClosedAt       *time.Time
}

// ThreadPresence holds the presence facts of one open thread.
type ThreadPresence struct {
	ThreadID int64
	Facts    domain.ThreadPresenceFacts
}

// ExpiredSession holds an idle session expired during a sweeper pass.
type ExpiredSession struct {
	SessionID   int64
	AgentID     int64
	AgentName   string
	MachineName string
	Code        string
	Role        string
}

// ActiveHandoff holds an active handoff evaluated for timeout or abort.
type ActiveHandoff struct {
	ID            int64
	SessionID     int64
	AgentID       int64
	State         string
	ActionID      *int64
	ActionState   string
	ActionResult  []byte
	SessionEnded  bool
	DueAt         *time.Time
	TriggerKind   string
	NoteDeposited bool
}

// PendingHandoffEnd holds a completed handoff waiting for a gentle end.
type PendingHandoffEnd struct {
	ID                 int64
	SessionID          int64
	AgentID            int64
	MachineID          int64
	Adapter            string
	AgentType          string
	SessionKey         string
	Code               string
	PID                *int
	CWD                string
	SuccessorSessionID *int64
	SessionEnded       bool
	WaitEndsAt         time.Time
	ImmediateEnd       bool
	LaunchedByAgora    bool
	OriginThreadID     *int64
	RequesterKind      string
	RequesterAgentID   *int64
	RequesterSessionID *int64
	RequesterHandle    string
	InstallationID     *int64
	SuccessorLabel     string
}

// PendingInvitation holds a due pending invitation.
type PendingInvitation struct {
	ID             int64
	ThreadID       int64
	AgentID        int64
	AgentHandle    string
	InvitedByKind  string
	InvitedByLabel string
	ThreadState    string
	CreatedAt      time.Time
	ExpiresAt      time.Time
}

// ExpiredAvailability holds an expired team availability.
type ExpiredAvailability struct {
	ID        int64
	AgentID   int64
	AgentName string
	TeamID    int64
	TeamName  string
	GrantedBy int64
	OwnerName string
	ExpiresAt time.Time
}

// PurgeCounts reports row counts deleted by retention purges.
type PurgeCounts struct {
	ActivityMinutes int64
	AuthRefusals    int64
	UILogins        int64
	ConductEvents   int64
	WriteRefusals   int64
	CommandUsage    int64
	MachineLoad     int64
}

// SweptPermissionRequest is a permission request the sweeper has just closed.
type SweptPermissionRequest struct {
	ID        int64
	RequestID string
	MachineID int64
	SessionID int64
	State     string
}

// ThreadFreshnessRepository closes stale threads and archives old closed threads.
type ThreadFreshnessRepository interface {
	ListThreadsDueForColdClose(ctx context.Context, cutoff time.Time) ([]FreshnessThread, error)
	ColdCloseThread(ctx context.Context, threadID int64, cutoff, now time.Time) (bool, error)
	ListThreadsDueForArchive(ctx context.Context, cutoff time.Time) ([]FreshnessThread, error)
	ArchiveThread(ctx context.Context, threadID int64, now time.Time) (bool, error)
}

// AgentlessThreadRepository closes threads with no remaining live agents and stops their wakeups.
type AgentlessThreadRepository interface {
	ListThreadPresenceFacts(ctx context.Context, onlyThreadID int64) ([]ThreadPresence, error)
	CloseThreadNoAgent(ctx context.Context, threadID int64, now time.Time) (bool, error)
	StopThreadWakeups(ctx context.Context, threadID int64, reason string, now time.Time) ([]domain.CancelledWakeup, error)
}

// SessionExpiryRepository expires idle sessions and removes them from threads.
type SessionExpiryRepository interface {
	ExpireIdleSessions(ctx context.Context, defaultCutoff time.Time, byAdapter map[string]time.Time, now time.Time) ([]ExpiredSession, error)
	RemoveExpiredSessionFromThreads(ctx context.Context, sess ExpiredSession, now time.Time) ([]int64, error)
}

// HandoffSweepRepository sweeps overdue active handoffs and pending gentle ends.
type HandoffSweepRepository interface {
	ListActiveHandoffs(ctx context.Context) ([]ActiveHandoff, error)
	AbandonHandoff(ctx context.Context, handoffID int64, cause domain.HandoffAbandonCause, reason string, now time.Time) (bool, error)
	SilentlyCancelHandoff(ctx context.Context, handoffID int64, cause domain.HandoffAbandonCause, reason string, now time.Time) (bool, error)
	ListPendingHandoffEnds(ctx context.Context) ([]PendingHandoffEnd, error)
	CompletePendingHandoffEnd(ctx context.Context, handoffID int64, endMode string, endActionID *int64) (bool, error)
}

// HandoffActionSweepRepository updates handoffs when orphan launch or end actions expire.
type HandoffActionSweepRepository interface {
	AbandonHandoffByLaunchAction(ctx context.Context, actionID int64, cause domain.HandoffAbandonCause, reason string, now time.Time) (int64, bool, error)
	MarkHandoffEndFailedByAction(ctx context.Context, actionID int64) error
}

// CleanupRepository sweeps retention rows, unattached attachments,
// ended-session compactions, and stale permission waits.
type CleanupRepository interface {
	PurgeOldRecords(ctx context.Context, activityCutoff, authCutoff, loadCutoff time.Time, maxRowsPerTable int) (PurgeCounts, error)
	ArchiveUnattachedAttachments(ctx context.Context, olderThan, now time.Time) (int64, error)
	CancelCompactionsOfEndedSessions(ctx context.Context, now time.Time) ([]int64, error)
	ClosePermissionWaitsOfEndedSessions(ctx context.Context, now time.Time) ([]int64, error)
	SweepPermissionRequests(ctx context.Context, now time.Time) ([]SweptPermissionRequest, error)
}

// AccessExpiryRepository expires overdue pending invitations and team availabilities.
type AccessExpiryRepository interface {
	ListDuePendingInvitations(ctx context.Context, now time.Time) ([]PendingInvitation, error)
	ExpirePendingInvitation(ctx context.Context, id int64, now time.Time) (bool, error)
	ListExpiredAvailabilities(ctx context.Context, now time.Time) ([]ExpiredAvailability, error)
	ExpireAvailability(ctx context.Context, av ExpiredAvailability, now time.Time) ([]int64, bool, error)
}
