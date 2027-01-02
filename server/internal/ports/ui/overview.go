package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type UIOverviewSeriesBucket struct {
	Bucket int
	Count  int
}

type UIRepoColorSlot struct {
	Repo  string
	Slot  int
	Color *string
}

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
	HandoffNoteChars *int
	HandoffState     string
	SpawnParentCode  *string
	SpawnParentID    *int64
	AccountType      domain.ToolAccountType
	PromptCacheTTL   domain.CacheWriteTTL
	LastCacheWrite5m int64
	LastCacheWrite1h int64
}

type UIOverviewSessionAncestor struct {
	ID         int64
	Code       string
	RelaunchOf *int64
}

type UIOverviewSessionWorkBucket struct {
	SessionID      int64
	OwnerUserID    int64
	Bucket         int
	WorkingSeconds int
	ContextTokens  *int64
	ContextAt      *time.Time
}

type UIOverviewSessionThreadCountRow struct {
	SessionID int64
	ThreadID  int64
	Count     int
	Recent    int
}

type UIOverviewHumanRow struct {
	AgentID  int64
	Handle   string
	Name     string
	Machine  string
	Repo     string
	LastSeen time.Time
	Threads  []UIOverviewHumanThreadRow
}

type UIOverviewHumanThreadRow struct {
	ThreadID int64
	Count    int
	Recent   int
	Member   bool
}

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
	Messages          int
	Recent            int
}

type UIOverviewSessionsRepository interface {
	GetOverviewFirstMessageAt(ctx context.Context, userID int64) (*time.Time, error)
	ListOverviewWindowSeriesBuckets(ctx context.Context, userID int64, windowStart time.Time, buckets, bucketMin int) ([]UIOverviewSeriesBucket, error)
	ListRepoColorSlots(ctx context.Context, userID int64) ([]UIRepoColorSlot, error)
	ListOverviewSessions(ctx context.Context, userID int64, now, presenceCut, windowStart time.Time, allTime bool) ([]UIOverviewSessionRow, error)
	ListOverviewSessionAncestors(ctx context.Context, sessionIDs []int64) ([]UIOverviewSessionAncestor, error)
	ListOverviewSessionThreadCounts(ctx context.Context, userID int64, sessionIDs []int64, windowStart, recentCutoff time.Time, allTime bool) ([]UIOverviewSessionThreadCountRow, error)
}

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

type UIOverviewWorkRepository interface {
	ListOverviewSessionWorkBuckets(ctx context.Context, sessionIDs []int64, windowStart time.Time, buckets int) ([]UIOverviewSessionWorkBucket, error)
	ListOverviewLauncherNodes(ctx context.Context, sessionIDs []int64) ([]UIOverviewLauncherNode, error)
	LoadOverviewSessionsBundle(ctx context.Context, req UIOverviewSessionsBundleRequest) (UIOverviewSessionsBundle, error)
}

type UIOverviewCrewsRepository interface {
	ListOverviewCrews(ctx context.Context, ownerUserID int64, threadIDs, sessionIDs []int64) ([]domain.ThreadCrew, error)
}

type UIOverviewActorsRepository interface {
	ListOverviewHumans(ctx context.Context, userID int64, windowStart, recentCutoff time.Time) ([]UIOverviewHumanRow, error)
	ListOverviewActiveGuests(ctx context.Context, userID int64, windowStart, recentCutoff time.Time) ([]UIOverviewGuestRow, error)
}
