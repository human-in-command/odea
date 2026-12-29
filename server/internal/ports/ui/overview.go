package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// UIOverviewSeriesBucket holds one bucket count in the overview message timeline.
type UIOverviewSeriesBucket struct {
	Bucket int
	Count  int
}

// UIRepoColorSlot holds a repository's assigned color slot and optional custom hex color.
type UIRepoColorSlot struct {
	Repo  string
	Slot  int
	Color *string
}

// UIOverviewSessionRow holds a raw session row for the Network overview.
type UIOverviewSessionRow struct {
	ID               int64
	AgentID          int64
	MachineID        int64
	OwnerUserID      int64
	OwnerDisplayName string
	Code             string
	Role             string
	Handle           string
	AgentName        string
	Repo             string
	AgentType        string
	StartedAt        time.Time
	EndedAt          *time.Time
	LastSeenAt       time.Time
	WakeMode         domain.WakeMode
	Model            *string
	Reasoning        *string
	DeliveryBlocked  *string
	Deliverer        *string
	DelivererAt      *time.Time
	HeartbeatAt      *time.Time
	ContextUsed      *int
	ContextMax       *int
	MetricNature     *string
	MetricState      *string
	MetricReason     *string
	MeasuredAt       *time.Time
	MeasuredFor      *time.Time
	RelaunchOf       *int64
	Machine          string
	ToolAccountID    *int64
	AccountProvider  string
	AccountLabel     string
	Hibernated       bool
	HibernatedAt     *time.Time
	// HandoffNoteChars is the length of the note a hibernated session left.
	HandoffNoteChars *int
	HandoffState     string
	// SpawnParentCode is the code of the session whose spawn action created this one.
	SpawnParentCode  *string
	AccountType      domain.ToolAccountType
	PromptCacheTTL   domain.CacheWriteTTL
	LastCacheWrite5m int64
	LastCacheWrite1h int64
}

// UIOverviewSessionAncestor holds one node in the recursive relaunch_of lineage.
type UIOverviewSessionAncestor struct {
	ID         int64
	Code       string
	RelaunchOf *int64
}

// UIOverviewSessionWorkBucket holds the working seconds one session logged in one
// half-hour bucket of the Network overview grid.
type UIOverviewSessionWorkBucket struct {
	SessionID      int64
	OwnerUserID    int64
	Bucket         int
	WorkingSeconds int
	// ContextTokens is the last prompt size measured in the bucket, nil when none was,
	// and ContextAt the minute it was measured in.
	ContextTokens *int64
	ContextAt     *time.Time
}

// UIOverviewSessionThreadCountRow holds a session's message and recent counts in a visible thread.
type UIOverviewSessionThreadCountRow struct {
	SessionID int64
	ThreadID  int64
	Count     int
	Recent    int
}

// UIOverviewHumanRow holds a human agent row owned by the viewer.
type UIOverviewHumanRow struct {
	AgentID  int64
	Handle   string
	Name     string
	Machine  string
	Repo     string
	LastSeen time.Time
}

// UIOverviewAgentThreadCountRow holds non-system message and recent counts for an agent and thread.
type UIOverviewAgentThreadCountRow struct {
	AgentID  int64
	ThreadID int64
	Count    int
	Recent   int
}

// UIOverviewGuestRow holds an active guest gateway row visible to the viewer.
type UIOverviewGuestRow struct {
	AgentID           int64
	Handle            string
	Name              string
	Machine           string
	DisplayName       string
	ThreadID          int64
	AgentLastSeenAt   time.Time
	GatewayLastSeenAt *time.Time
	PreviousCallAt    *time.Time
	ReadUpTo          int64
}

// UIHumanThreadParticipation pairs a human agent ID with a thread ID they participate in.
type UIHumanThreadParticipation struct {
	AgentID  int64
	ThreadID int64
}

// UIOverviewSessionsRepository reads overview window, color slots, and session projections.
type UIOverviewSessionsRepository interface {
	GetOverviewFirstMessageAt(ctx context.Context, userID int64) (*time.Time, error)
	ListOverviewWindowSeriesBuckets(ctx context.Context, userID int64, windowStart time.Time, buckets, bucketMin int) ([]UIOverviewSeriesBucket, error)
	ListRepoColorSlots(ctx context.Context, userID int64) ([]UIRepoColorSlot, error)
	ListOverviewSessions(ctx context.Context, userID int64, now, presenceCut, windowStart time.Time, allTime bool) ([]UIOverviewSessionRow, error)
	ListOverviewSessionAncestors(ctx context.Context, sessionIDs []int64) ([]UIOverviewSessionAncestor, error)
	ListOverviewSessionThreadCounts(ctx context.Context, userID int64, sessionIDs []int64, windowStart, recentCutoff time.Time, allTime bool) ([]UIOverviewSessionThreadCountRow, error)
}

// UIOverviewLauncherNode holds one session of a launcher graph.
type UIOverviewLauncherNode struct {
	SessionID     int64
	Code          string
	RelaunchOf    *int64
	SpawnParentID *int64
}

type UIOverviewDeclaredModelsRow struct {
	MachineID int64
	Tool      string
	ModelsRaw []byte
}

type UIOverviewToolOutageRow struct {
	MachineID int64
	Tool      string
}

type UIOverviewSessionsBundleRequest struct {
	UserID          int64
	Now             time.Time
	PresenceCut     time.Time
	WindowStart     time.Time
	RecentCutoff    time.Time
	AllTime         bool
	WorkWindowStart time.Time
	WorkBuckets     int
}

type UIOverviewSessionsBundle struct {
	Loaded             bool
	Sessions           []UIOverviewSessionRow
	SessionExtras      []OverviewSessionExtraRow
	LauncherNodes      []UIOverviewLauncherNode
	WorkBuckets        []UIOverviewSessionWorkBucket
	ThreadCounts       []UIOverviewSessionThreadCountRow
	DeclaredModels     []UIOverviewDeclaredModelsRow
	ToolOutages        []UIOverviewToolOutageRow
	DeliveryStates     map[int64]domain.DeliverySessionState
	LevelOverrides     map[int64][]domain.UserLevelOverride
	LevelChoices       map[int64][]domain.LevelModelChoice
	ForeignPublicNames map[int64]domain.PublicAgentName
	OwnerProjectIndex  *domain.ProjectIndex
	SessionProjects    map[int64]domain.ProjectIndexRepo
	RequestedLevels    map[int64]string
}

// UIOverviewWorkRepository reads the per-session work and the launcher graph of the
// Network overview.
type UIOverviewWorkRepository interface {
	ListOverviewSessionWorkBuckets(ctx context.Context, sessionIDs []int64, windowStart time.Time, buckets int) ([]UIOverviewSessionWorkBucket, error)
	ListOverviewLauncherNodes(ctx context.Context, sessionIDs []int64) ([]UIOverviewLauncherNode, error)
	LoadOverviewSessionsBundle(ctx context.Context, req UIOverviewSessionsBundleRequest) (UIOverviewSessionsBundle, error)
}

// UIOverviewActorsRepository reads overview human and guest actor projections.
type UIOverviewActorsRepository interface {
	ListOverviewHumans(ctx context.Context, userID int64) ([]UIOverviewHumanRow, error)
	ListOverviewHumanThreadCounts(ctx context.Context, agentIDs []int64, windowStart, recentCutoff time.Time) ([]UIOverviewAgentThreadCountRow, error)
	ListOverviewActiveGuests(ctx context.Context, userID int64) ([]UIOverviewGuestRow, error)
	ListHumanThreadParticipations(ctx context.Context, agentIDs []int64) ([]UIHumanThreadParticipation, error)
	ListOverviewGuestVolumes(ctx context.Context, agentIDs, threadIDs []int64, windowStart, recentCutoff time.Time) ([]UIOverviewAgentThreadCountRow, error)
}
