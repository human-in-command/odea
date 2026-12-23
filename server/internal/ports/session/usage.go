package session

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// UsageSessionRow holds the aggregated session, agent, machine, context, and
// token counter fields needed to assemble the UI usage screen.
type UsageSessionRow struct {
	ID                 int64
	Code               string
	Role               string
	Agent              string
	AgentType          string
	Machine            string
	Repo               string
	Adapter            string
	ToolAccountID      *int64
	AccountProvider    string
	AccountLabel       string
	BillingTier        domain.BillingTier
	Model              *string
	Reasoning          *string
	StartedAt          time.Time
	EndedAt            *time.Time
	ContextUsed        *int
	ContextMax         *int
	ContextNature      *string
	InTok              int64
	OutTok             int64
	CRTok              int64
	CWTok              int64
	CacheWriteReported bool
	Requests           int64
	// RequestsReported: the session's tool sent a request counter (or non-null minutes).
	RequestsReported bool

	// Consolidated fields populated by LoadUsageWindowBundle to avoid extra
	// spawn-action and session-project round-trips.
	SpawnActionID        *int64
	SpawnActionType      string
	SpawnRequesterHandle string
	SpawnOriginThreadID  *int64
	SpawnParameters      []byte
	RepositoryID         *int64
	RepoRemote           string
	RepoRoot             string
	CWD                  string
	MachineID            int64
	AgentRepo            string
}

// SessionSpawnActionRow holds raw spawn action metadata used to attribute
// launcher, origin thread, and requested reasoning level to a session.
type SessionSpawnActionRow struct {
	SessionID       int64
	ResultRaw       []byte
	RequesterHandle string
	OriginThreadID  *int64
	ParametersRaw   []byte
}

// SessionMessageCounts tracks non-system messages posted by a session both
// inside the requested usage window and over the session's lifetime.
type SessionMessageCounts struct {
	InWindow int64
	Total    int64
}

// AccountUsageBucket aggregates real observed token/request/session volume.
type AccountUsageBucket struct {
	Tokens             int64 `json:"tokens"`
	Input              int64 `json:"input"`
	Output             int64 `json:"output"`
	CacheRead          int64 `json:"cache_read"`
	CacheWrite         int64 `json:"cache_write"`
	CacheWriteReported bool  `json:"cache_write_reported"`
	Requests           int64 `json:"requests"`
	RequestsReported   bool  `json:"requests_reported"`
	Sessions           int64 `json:"sessions"`
}

// AccountUsageSummary holds 24h and 7d real observed consumption plus 7 daily
// token buckets (oldest to newest) for sparklines on Subscriptions and ribbon.
type AccountUsageSummary struct {
	Last24h AccountUsageBucket
	Last7d  AccountUsageBucket
	Daily7d [7]int64
}

// OwnerAccountUsageSummary indexes account usage summaries by tool_account_id
// and by resolved provider (fallback for legacy sessions without tool_account_id).
type OwnerAccountUsageSummary struct {
	ByAccount  map[int64]AccountUsageSummary
	ByProvider map[string]AccountUsageSummary
}

// HandoffUsageRow is one handoff of an owner reduced to what the usage screen
// counts: how it started (trigger_kind), how far it went (state) and when.
type HandoffUsageRow struct {
	TriggerKind string
	State       string
	EndMode     string
	RequestedAt time.Time
	DoneAt      *time.Time
	// DepositedAt is set when a sleep's note was deposited (the session slept).
	DepositedAt *time.Time
	// WakeAttempted is true when a launch action carries the handoff (action_id).
	WakeAttempted bool
}

// UsageAccountRow is one tool account of an owner with what the usage screen
// needs to place it among paid, free and local subscriptions.
type UsageAccountRow struct {
	ID                  int64
	Provider            string
	Label               string
	Type                string
	BillingTier         string
	BillingTierOverride string
	LastActivityAt      *time.Time
	ActiveSeconds7d     int64
}

// HandoffLineageEdge is one completed handoff from a session to its successor.
type HandoffLineageEdge struct {
	PredecessorID int64
	SuccessorID   int64
	TriggerKind   string
	RequestedAt   time.Time
	DoneAt        time.Time
}

// LineageSessionRow is a session of a handoff chain reduced to what the usage
// screen shows of it, whether or not it ran in the usage window.
type LineageSessionRow struct {
	ID           int64
	Code         string
	Role         string
	Tool         string
	Model        *string
	BillingTier  domain.BillingTier
	AccountLabel string
	StartedAt    time.Time
	EndedAt      *time.Time
}

// SessionLineageData holds every handoff chain touching the requested sessions.
type SessionLineageData struct {
	Edges    []HandoffLineageEdge
	Sessions []LineageSessionRow
}

// SessionMinuteRow is one recorded activity minute of a session. CacheWrite and
// Requests are null when the session's tool does not report them.
type SessionMinuteRow struct {
	Minute         time.Time
	WorkingSeconds int
	Reasoning      *string
	Input          int64
	Output         int64
	CacheRead      int64
	CacheWrite     *int64
	Requests       *int64
}

// SessionHandoffEventRow is a handoff or sleep event of a session: kind is one
// of handoff_out, handoff_failed, hibernate or wake.
type SessionHandoffEventRow struct {
	HandoffID       int64
	Kind            string
	At              time.Time
	TargetSessionID *int64
}

// AccountCycleQuery asks for the volume one tool account consumed over
// [From, To).
type AccountCycleQuery struct {
	AccountID int64
	From, To  time.Time
}

// SessionMinuteDetail is what the minute detail of one session reads. Found is
// false when the session does not exist or is not the owner's.
type SessionMinuteDetail struct {
	Found   bool
	Session LineageSessionRow
	Minutes []SessionMinuteRow
	Events  []SessionHandoffEventRow
}

// SessionUsageRepository loads the session activity shown by the UI usage screen.
type SessionUsageRepository interface {
	ListOwnerRepoColors(ctx context.Context, ownerUserID int64) (map[string]int, error)
	GetOldestActivityMinute(ctx context.Context) (*time.Time, error)
	ListSessionMessageCounts(ctx context.Context, sessionIDs []int64, since, until time.Time) (map[int64]SessionMessageCounts, error)
	ListOwnerHandoffUsage(ctx context.Context, ownerUserID int64, since, until time.Time) ([]HandoffUsageRow, error)
	ListSessionLineage(ctx context.Context, ownerUserID int64, sessionIDs []int64) (SessionLineageData, error)
	GetSessionMinuteDetail(ctx context.Context, ownerUserID, sessionID int64, from, to time.Time) (SessionMinuteDetail, error)
}

// LaunchChains are the handoff chains of a set of sessions (#836).
type LaunchChains struct {
	Sessions []domain.UsageChainSession
	Edges    []domain.UsageChainEdge
}

// SessionLaunchUsageRepository resolves the launch actions and threads
// behind usage sessions.
type SessionLaunchUsageRepository interface {
	ListSessionSpawnActions(ctx context.Context, sessionIDs []int64) ([]SessionSpawnActionRow, error)
	ListOwnerLaunchChains(ctx context.Context, ownerUserID int64, sessionIDs []int64) (LaunchChains, error)
	ListThreadSubjectsByIDs(ctx context.Context, threadIDs []int64) (map[int64]string, error)
}

// AccountUsageRepository loads the consumption of tool accounts for the
// usage and quotas/subscriptions endpoints.
type AccountUsageRepository interface {
	ListOwnerQuotaHistoryInRange(ctx context.Context, ownerUserID int64, since, until time.Time) ([]domain.QuotaHistorySample, error)
	ListOwnerAccountUsageSummary(ctx context.Context, ownerUserID int64, now time.Time) (OwnerAccountUsageSummary, error)
	ListOwnerAccountCycleVolumes(ctx context.Context, ownerUserID int64, cycles []AccountCycleQuery) ([]domain.UsageCycleVolume, error)
}

// SessionUsageLegacyRepository keeps the per-table reads superseded by
// SessionUsageBatchRepository.
type SessionUsageLegacyRepository interface {
	ListUsageSessions(ctx context.Context, ownerUserID int64, since, until time.Time) ([]UsageSessionRow, error)
	ListUsageMinuteSamples(ctx context.Context, sessionIDs []int64, since, until time.Time, stepSeconds float64, maxBar int64) (map[int64][]domain.UsageMinuteSample, error)
	ListUsageCacheMinutes(ctx context.Context, sessionIDs []int64, since, until time.Time) (map[int64][]domain.UsageCacheMinute, error)
	ListOwnerUsageAccounts(ctx context.Context, ownerUserID int64, now time.Time) ([]UsageAccountRow, error)
}

// UsageWindowBundle holds the sessions, minute-bucketed samples, and
// cache-efficiency minutes loaded in one consolidated activity_minutes scan.
type UsageWindowBundle struct {
	Sessions     []UsageSessionRow
	Samples      map[int64][]domain.UsageMinuteSample
	CacheMinutes map[int64][]domain.UsageCacheMinute
	CostMinutes  map[int64][]domain.UsageCostMinute
}

// OwnerUsageAccountsAndSummary holds an owner's tool accounts (with last
// activity timestamp and 7d working seconds) and 24h/7d usage summary
// loaded in one consolidated query.
type OwnerUsageAccountsAndSummary struct {
	Accounts []UsageAccountRow
	Summary  OwnerAccountUsageSummary
}

// SessionUsageBatchRepository provides single-scan consolidated reads for
// the UI usage screen while preserving individual methods on
// SessionUsageLegacyRepository.
type SessionUsageBatchRepository interface {
	LoadUsageWindowBundle(ctx context.Context, ownerUserID int64, since, until time.Time, stepSeconds float64, maxBar int64, includeCacheMinutes bool) (UsageWindowBundle, error)
	LoadOwnerUsageAccountsAndSummary(ctx context.Context, ownerUserID int64, now time.Time) (OwnerUsageAccountsAndSummary, error)
}
