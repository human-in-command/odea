package worker

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// HeldMessages is what a session did not receive: the date of the latest message
// or wake-up, and the threads it is in where one is held.
type HeldMessages struct {
	Since     time.Time
	ThreadIDs []int64
}

// CreditSession holds an open non-human session evaluated by credit failover.
type CreditSession struct {
	SessionID        int64
	AgentID          int64
	AgentName        string
	AgentType        string
	MachineID        int64
	MachineName      string
	OwnerUserID      int64
	OwnerDisplayName string
	Code             string
	Role             string
	Adapter          string
	ToolAccountID    *int64
	InstallationID   *int64
	Model            string
	Reasoning        string
	Repo             string
	CWD              string
	SessionKey       string
	StartedAt        time.Time
	LastOwnMessageAt *time.Time
	// WaitingSince dates the latest message or wake-up the session has not
	// answered, WaitingThreadIDs the threads it is in where one waits.
	WaitingSince       *time.Time
	WaitingThreadIDs   []int64
	HasActiveHandoff   bool
	ActiveHandoffID    *int64
	ActiveHandoffState string
	AlreadyRelayed     bool
	// CreditSwitchedLineage: the session, or one it succeeds, was already
	// switched on exhausted credit.
	CreditSwitchedLineage bool
	HasPendingTerminate   bool
	AbandonedAutoCount    int
	LastAbandonedAt       *time.Time
	LastOwnerAutoAt       *time.Time
	HasHumanThread        bool
	LaunchedByAgora       bool
	LaunchOriginThreadID  *int64
	ParentSessionID       *int64
	ParentOutageEpisode   string
	LaunchBrief           string
	// NeverWorked: the session never wrote a message and never finished a turn
	// (no own non-system message, no token request recorded). Only such a session
	// is ended by the duplicate-relaunch rule (#1007).
	NeverWorked bool
	// ChainRunning: an Odea-chosen launch of this session is still alive (a
	// launch requested or in progress, or a finished one whose session has not
	// finished its first turn). The relay leaves such sessions alone (#1007 C).
	ChainRunning bool
	// TurnCutAt dates the failed turn of kind quota the session has not got over
	// (nil when its last turn ended normally); TurnWaitUntil, the time it waits for
	// when the limit lifts within minutes.
	TurnCutAt     *time.Time
	TurnWaitUntil *time.Time
	// WorkThreadIDs: the open threads the session takes part in, latest first —
	// where a line or a wake-up reaches it, whatever the launch origin.
	WorkThreadIDs []int64
	// LaunchParams are the parameters of the session's last launch action (model,
	// effort, level), nil when it has none.
	LaunchParams []byte
}

// CreditFailoverReadRepository loads owners, accounts, quotas, launch outcomes,
// held messages, and open sessions evaluated by the credit failover loop.
type CreditFailoverReadRepository interface {
	ListToolAccountOwners(ctx context.Context) ([]int64, error)
	ListOwnerToolAccounts(ctx context.Context, ownerUserID int64) ([]domain.ToolAccount, error)
	ListOwnerQuotas(ctx context.Context, ownerUserID int64) ([]domain.QuotaWindow, error)
	ListRecentProviderLaunchOutcomes(ctx context.Context, ownerUserID int64, since time.Time) ([]domain.ProviderLaunchOutcome, error)
	ListHeldMessages(ctx context.Context, ownerUserID int64, since time.Time) (map[int64]HeldMessages, error)
	ListOpenCreditSessions(ctx context.Context, ownerUserID int64, aliveCutoff time.Time) ([]CreditSession, error)
}

// CreditOwnerConfigRepository loads owner auto-switch preferences,
// installations, and level model choices for credit failover.
type CreditOwnerConfigRepository interface {
	GetOwnerAutoSwitchOnUnavailable(ctx context.Context, ownerUserID int64) (bool, error)
	ListOwnerInstallations(ctx context.Context, ownerUserID int64) ([]domain.Installation, error)
	ListUserLevelOverrides(ctx context.Context, ownerUserID int64) ([]domain.UserLevelOverride, error)
	ListUserLevelModelChoices(ctx context.Context, ownerUserID int64) ([]domain.LevelModelChoice, error)
}

// CreditArbitrationRepository reads cooldowns, pause-notice deduplication, and
// target selection state for credit failover arbitration.
type CreditArbitrationRepository interface {
	ListRecentCreditSwitches(ctx context.Context, ownerUserID int64, since time.Time) ([]domain.RecentCreditSwitch, error)
	CreditPauseNoticeAlreadyPosted(ctx context.Context, threadID int64, provider, resetCycle string) (bool, error)
	ListProviderLastLaunches(ctx context.Context, ownerUserID int64) ([]domain.ProviderLastLaunch, error)
	ListOpenSessionsForArbitration(ctx context.Context, ownerUserID int64) ([]domain.ArbitrationSession, error)
	ListInventoryChoicesByMachine(ctx context.Context, machineID int64) ([]domain.InventoryChoice, error)
}

// CreditRescueRepository persists turn-cut state, duplicate-relaunch checks,
// and emergency rescue handoffs.
type CreditRescueRepository interface {
	CountLaterThreadLaunches(ctx context.Context, ownerUserID, threadID int64, role string, after time.Time, excludeActionID int64) (int, error)
	ListLineageLeftAccounts(ctx context.Context, sessionID int64, since time.Time) ([]domain.LeftAccount, error)
	SetSessionTurnWait(ctx context.Context, sessionID int64, until time.Time) error
	ClearSessionTurnCut(ctx context.Context, sessionID int64) error
	CreateAutoHandoff(ctx context.Context, h domain.Handoff) (domain.Handoff, error)
	UpdateHandoffRescueLaunch(ctx context.Context, handoffID int64, note string, actionID int64, now time.Time) (bool, error)
}

// CreditHandoffContextRepository loads original role/brief, thread inventory,
// and spawned sessions to build emergency rescue handoff instructions.
type CreditHandoffContextRepository interface {
	ResolveHandoffOriginalContext(ctx context.Context, sessionID int64) (string, string, error)
	ResolveHandoffLastKnownNote(ctx context.Context, sessionID int64) (string, time.Time, error)
	BuildSessionThreadInventory(ctx context.Context, sessionID, agentID int64, now time.Time) ([]domain.HandoffThreadInventory, error)
	ListAliveSpawnedSessions(ctx context.Context, sessionID int64) ([]domain.HandoffLaunchedSession, int, error)
	TakesPartInTeamThread(ctx context.Context, sessionID int64) (bool, error)
}
