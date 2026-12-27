package httpx

import (
	"context"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

// AgentIdentityRaw holds raw database fields for an agent identity row.
type AgentIdentityRaw struct {
	AgentID          int64
	Name             string
	DisplayName      string
	Machine          string
	AgentType        string
	Repo             string
	Handle           string
	OwnerUserID      int64
	OwnerDisplayName string
}

// SessionRuntimeRaw holds raw runtime fields for a session row.
type SessionRuntimeRaw struct {
	ID              int64
	Code            string
	Role            string
	MachineID       int64
	AgentType       string
	EndedAt         *time.Time
	LastSeenAt      time.Time
	Model           *string
	Reasoning       *string
	Deliverer       *string
	DelivererAt     *time.Time
	HeartbeatAt     *time.Time
	Caps            []byte
	CtxUsed         *int
	CtxMax          *int
	MNature         *string
	MState          *string
	MReason         *string
	MMeasuredAt     *time.Time
	MMeasuredFor    *time.Time
	DeliveryBlocked string
	ToolAccountID   *int64
	Provider        string
	AccountLabel    string
}

// SessionListRaw holds lightweight session fields needed for thread lists.
type SessionListRaw struct {
	ID            int64
	Code          string
	Role          string
	Model         *string
	ToolAccountID *int64
	Provider      string
	AccountLabel  string
}

// identitySource is what agent and session identities are read from.
type identitySource interface {
	ListAgentIdentityRows(ctx context.Context, agentIDs []int64) ([]AgentIdentityRaw, error)
	ListSessionRuntimeRows(ctx context.Context, sessionIDs []int64) ([]SessionRuntimeRaw, error)
	ListSessionListRows(ctx context.Context, sessionIDs []int64) ([]SessionListRaw, error)
	ResolvePublicAgentNames(ctx context.Context, agentIDs []int64, sessionByAgent map[int64]int64) map[int64]domain.PublicAgentName
	ResolveThreadAgentIDsByRefs(ctx context.Context, threadID int64, handles []string, bareNames []string) []int64
}

// TextRefTargets are the ids a text mentions, to resolve in one batch.
type TextRefTargets struct {
	ThreadIDs   []int64
	MessageIDs  []int64
	DocumentIDs []int64
}

// TextRefQueryRow is one reference target the viewer may see.
type TextRefQueryRow struct {
	Kind             string
	ID               int64
	ThreadID         int64
	Title            string
	ThreadTitle      string
	AuthorName       string
	AgentType        string
	OwnerUserID      int64
	OwnerDisplayName string
	CreatedAt        *time.Time
}

// viewSource is what the interface read models shared by several views come from.
type viewSource interface {
	ResolveTextRefs(ctx context.Context, viewerUserID int64, targets TextRefTargets) ([]TextRefQueryRow, error)
	ListAgentAvailabilityRefs(ctx context.Context, teamID int64, agentIDs []int64, now time.Time) map[int64]string
	ListAgentAvailabilityRefsByTeams(ctx context.Context, teamIDs []int64, agentIDs []int64, now time.Time) map[int64]map[int64]string
	ListPersistedUserActivity(ctx context.Context, userIDs []int64) (map[int64]time.Time, error)
	ListLastHumanMessages(ctx context.Context, viewerUserID int64, userIDs []int64, threadID int64) (map[int64]time.Time, error)
	TeamContexts() ports.TeamContextRepository
	LoadOverviewSessionSpaces(ctx context.Context, userID int64, sessionIDs []int64) (map[int64]domain.SpaceSet, []apiv3.UnreadPart)
	LoadOverviewSessionProjects(ctx context.Context, userID int64, sessionIDs []int64) map[int64]domain.ProjectIndexRepo
	LoadOverviewRequestedLevels(ctx context.Context, sessionIDs []int64) map[int64]string
	UserSpaceExists(ctx context.Context, userID int64, key string) (bool, error)
	RepoColors(ctx context.Context, userID int64) map[string]RepoColor
}

// DeclaredModelsRow holds the raw models JSON an installation declares, with its machine.
type DeclaredModelsRow struct {
	MachineID int64
	Tool      string
	ModelsRaw []byte
}

// installationSource tells what the tools installed on machines declare.
type installationSource interface {
	ListInstallationsDeclaredModels(ctx context.Context, machineIDs []int64) []DeclaredModelsRow
	ListActiveToolOutages(ctx context.Context, machineIDs []int64, now time.Time) ([]domain.ToolOutage, error)
}

// levelSource gives delivery states and the levels users chose.
type levelSource interface {
	GetDeliverySessionStates(ctx context.Context, sessionIDs []int64) (map[int64]domain.DeliverySessionState, error)
	ListUserLevelOverridesByOwners(ctx context.Context, ownerUserIDs []int64) (map[int64][]domain.UserLevelOverride, error)
	ListUserLevelModelChoicesByOwners(ctx context.Context, ownerUserIDs []int64) (map[int64][]domain.LevelModelChoice, error)
}

// PublicNames memoizes public-name resolutions for one request.
type PublicNames interface {
	ResolveWithCache(
		agentIDs []int64,
		sessionByAgent map[int64]int64,
		resolve func(ids []int64, sessions map[int64]int64) map[int64]domain.PublicAgentName,
	) map[int64]domain.PublicAgentName
}

// ReadModel reads what several views show alike. A nil source means the service
// behind it is not wired: its readings are then empty.
type ReadModel struct {
	Clock            ports.Clock
	Ephemeral        ports.PresenceStore
	Messaging        identitySource
	PublicAgentNames ports.PublicAgentNameResolver
	UI               viewSource
	Sessions         installationSource
	Orchestration    levelSource
	Teams            ports.TeamContextRepository
	PresenceTracker  *UserPresenceTracker
	// LoadContexts and LoadContextsWith derive the context of threads.
	LoadContexts     func(ctx context.Context, userID int64, threadIDs []int64) map[int64]ThreadContext
	LoadContextsWith func(ctx context.Context, userID int64, threadIDs []int64, idx *domain.ProjectIndex, idxErr error) map[int64]ThreadContext
	NameCacheFrom    func(ctx context.Context) PublicNames
	// DBReady says whether a database backs the instance.
	DBReady bool
}

func (rd *ReadModel) nameCache(ctx context.Context) PublicNames {
	if rd.NameCacheFrom == nil {
		return nil
	}
	return rd.NameCacheFrom(ctx)
}
