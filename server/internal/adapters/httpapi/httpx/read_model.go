package httpx

import (
	"context"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// identitySource is what agent and session identities are read from.
type identitySource interface {
	ListAgentIdentityRows(ctx context.Context, agentIDs []int64) ([]ports.AgentIdentityRaw, error)
	ListSessionRuntimeRows(ctx context.Context, sessionIDs []int64) ([]ports.SessionRuntimeRaw, error)
	ListSessionListRows(ctx context.Context, sessionIDs []int64) ([]ports.SessionListRaw, error)
	ResolvePublicAgentNames(ctx context.Context, agentIDs []int64, sessionByAgent map[int64]int64) map[int64]domain.PublicAgentName
	ResolveThreadAgentIDsByRefs(ctx context.Context, threadID int64, handles []string, bareNames []string) []int64
}

// viewSource is what the interface read models shared by several views come from.
type viewSource interface {
	ResolveTextRefs(ctx context.Context, viewerUserID int64, targets ports.UITextRefTargets) ([]ports.UITextRefRow, error)
	ListAgentAvailabilityRefs(ctx context.Context, teamID int64, agentIDs []int64, now time.Time) map[int64]string
	ListAgentAvailabilityRefsByTeams(ctx context.Context, teamIDs []int64, agentIDs []int64, now time.Time) map[int64]map[int64]string
	ListPersistedUserActivity(ctx context.Context, userIDs []int64) (map[int64]time.Time, error)
	ListLastHumanMessages(ctx context.Context, viewerUserID int64, userIDs []int64, threadID int64) (map[int64]time.Time, error)
	TeamContexts() ports.TeamContextRepository
	LoadOverviewSessionSpaces(ctx context.Context, userID int64, sessionIDs []int64) map[int64]domain.SpaceSet
	UserSpaceExists(ctx context.Context, userID int64, key string) (bool, error)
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
	Ephemeral        ports.EphemeralStore
	Messaging        identitySource
	PublicAgentNames ports.PublicAgentNameResolver
	UI               viewSource
	Sessions         installationSource
	Orchestration    levelSource
	Teams            ports.TeamContextRepository
	PresenceTracker  *UserPresenceTracker
	// LoadContexts and LoadContextsWith derive the context of threads.
	LoadContexts     func(ctx context.Context, userID int64, threadIDs []int64) map[int64]ThreadContext
	LoadContextsWith func(ctx context.Context, userID int64, threadIDs []int64, idx *domain.ProjectIndex) map[int64]ThreadContext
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
