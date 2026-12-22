package projects

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// Repositories manages core durable repository CRUD and listing queries.
type Repositories interface {
	CreateRepository(ctx context.Context, r domain.Repository) (domain.Repository, error)
	GetRepository(ctx context.Context, id int64) (domain.Repository, error)
	GetRepositoryByCanonicalKey(ctx context.Context, ownerUserID int64, key string) (domain.Repository, bool, error)
	GetRepositoryByName(ctx context.Context, ownerUserID int64, name string) (domain.Repository, bool, error)
	ListRepositories(ctx context.Context, ownerUserID int64, includeMerged bool) ([]domain.Repository, error)
}

// RepositoryLookups queries repositories by presence path, dispute status, and key/forge aliases.
type RepositoryLookups interface {
	// GetRepositoryByPresencePath finds the owner's unmerged repository whose declared presence on
	// the machine contains the path (longest matching presence path wins).
	GetRepositoryByPresencePath(ctx context.Context, ownerUserID, machineID int64, path string) (domain.Repository, bool, error)
	// ListDisputedRepositories lists the owner's unmerged repositories whose sheet is currently disputed.
	ListDisputedRepositories(ctx context.Context, ownerUserID int64) ([]domain.Repository, error)
	ListKeyAliasesForOwner(ctx context.Context, ownerUserID int64) (map[int64][]string, error)
	ListKeyAliasesForRepo(ctx context.Context, repoID int64) ([]string, error)
	// ListForgeAliases returns the owner's forge host aliases.
	ListForgeAliases(ctx context.Context, ownerUserID int64) ([]domain.ForgeAlias, error)
}

// RepositoryKeys mutates canonical keys, key aliases, and display names.
type RepositoryKeys interface {
	UpdateRepositoryKeys(ctx context.Context, ownerUserID, repoID int64, canonicalKey string, aliases []string, now time.Time) error
	PromoteRepositoryCanonicalKey(ctx context.Context, ownerUserID, repoID int64, newCanonicalKey, oldCanonicalKey string, now time.Time) error
	UpdateRepositoryDisplayNameIfAvailable(ctx context.Context, ownerUserID, repoID int64, candidates []string, now time.Time) (string, bool, error)
}

// Projects manages repository settings flags and session repository context.
type Projects interface {
	UpdateRepositorySpaces(ctx context.Context, ownerUserID, repoID int64, spaceKeys []string, allSpaces bool, now time.Time) error
	UpdateRepositoryClientZDR(ctx context.Context, ownerUserID, repoID int64, clientZDR bool, now time.Time) error
	UpdateRepositoryNoSupervised(ctx context.Context, ownerUserID, repoID int64, noSupervised bool, now time.Time) error
	UpdateRepositoryStatus(ctx context.Context, ownerUserID, repoID int64, status domain.ProjectStatus, now time.Time) error
	GetSessionCWD(ctx context.Context, sessionID int64) (string, error)
	// GetSessionRepoContext returns the working directory, git root and linked repository of a session.
	GetSessionRepoContext(ctx context.Context, sessionID int64) (SessionRepoContext, error)
}

// ProjectMarks manages repository sheet metadata, verification, and review marks.
type ProjectMarks interface {
	UpdateRepositorySheetMeta(ctx context.Context, repoID int64, version int, status string, clearMark bool, now time.Time) error
	VerifyRepository(ctx context.Context, repoID int64, verifiedBy string, now time.Time) error
	MarkRepository(ctx context.Context, repoID int64, mark, reason, by string, now time.Time) error
	// ClearRepositoryMark removes any review mark from a repository.
	ClearRepositoryMark(ctx context.Context, repoID int64, now time.Time) error
}

// Sheets manages repository sheet versions and session liaison/external checks.
type Sheets interface {
	CreateSheetVersion(ctx context.Context, v domain.RepositorySheetVersion) (domain.RepositorySheetVersion, error)
	GetSheetVersion(ctx context.Context, repoID int64, version int) (domain.RepositorySheetVersion, error)
	ListSheetVersions(ctx context.Context, repoID int64) ([]domain.RepositorySheetVersion, error)
	ListLatestSheetVersionsForOwner(ctx context.Context, ownerUserID int64) (map[int64]domain.RepositorySheetVersion, error)
	IsLiaisonSession(ctx context.Context, sessionID int64) (bool, error)
	SessionHasExternalThread(ctx context.Context, agentID, sessionID, ownerUserID int64, now time.Time) (bool, error)
}

// ThreadSheets manages thread scope and thread sheet visibility.
type ThreadSheets interface {
	GetThreadScope(ctx context.Context, threadID int64) (ThreadScopeInfo, error)
	ListThreadParticipantInfo(ctx context.Context, threadID int64) ([]ThreadParticipantRepoInfo, error)
	ListActiveGatewaysForThread(ctx context.Context, threadID int64, now time.Time) ([]ActiveGatewayInfo, error)
	ListThreadSheetVisibility(ctx context.Context, threadID int64) (map[int64]domain.ThreadSheetVisibility, error)
	UpsertThreadSheetVisibility(ctx context.Context, v domain.ThreadSheetVisibility) (domain.ThreadSheetVisibility, error)
}

// Presence manages repository presences on machines.
type Presence interface {
	UpsertPresence(ctx context.Context, p domain.RepositoryPresence) (domain.RepositoryPresence, error)
	UpsertMeasuredPresence(ctx context.Context, repoID, machineID int64, path string, measured domain.MeasuredPresence, measuredAt time.Time, measuredBy string, now time.Time) (domain.RepositoryPresence, error)
	ListPresencesForRepo(ctx context.Context, repoID int64) ([]domain.RepositoryPresence, error)
	// ListLiveSessionFolders lists the working folders of the repository's open sessions on a
	// machine that were seen since the given time.
	ListLiveSessionFolders(ctx context.Context, repoID, machineID int64, since time.Time) ([]string, error)
	ListPresencesForOwner(ctx context.Context, ownerUserID int64) (map[int64][]domain.RepositoryPresence, error)
}

// PresenceActivity queries owner machines, liveness, and agent activity.
type PresenceActivity interface {
	FindMachineByName(ctx context.Context, ownerUserID int64, name string) (domain.Machine, error)
	ListOwnerMachines(ctx context.Context, ownerUserID int64) ([]domain.Machine, error)
	ListOwnerAgentActivity(ctx context.Context, ownerUserID int64, since time.Time) ([]domain.AgentActivityRow, error)
	// ListOwnerMachineLiveness returns connector and session liveness per owner machine id.
	ListOwnerMachineLiveness(ctx context.Context, ownerUserID int64) (map[int64]domain.MachineLiveness, error)
	// ListOwnerAgentThreads lists open or recently active threads joined by the owner's agents.
	ListOwnerAgentThreads(ctx context.Context, ownerUserID int64, since time.Time) ([]domain.AgentThreadRow, error)
}

// Drifts manages collector drift detection and resolution.
type Drifts interface {
	// UpsertDrift records a drift without ever reopening a resolved one.
	UpsertDrift(ctx context.Context, d domain.RepositoryDrift) (domain.RepositoryDrift, error)
	// InsertDriftIfNew inserts a drift once per (repository, machine, fingerprint); isNew is false
	// when it was already known (open or resolved), in which case the stored row is returned untouched.
	InsertDriftIfNew(ctx context.Context, d domain.RepositoryDrift) (drift domain.RepositoryDrift, isNew bool, err error)
	ListOpenDriftsForRepo(ctx context.Context, repoID int64) ([]domain.RepositoryDrift, error)
	ListOpenDriftsForOwner(ctx context.Context, ownerUserID int64) (map[int64][]domain.RepositoryDrift, error)
	ResolveOpenDriftsForRepo(ctx context.Context, repoID int64, resolvedBy, resolution string, now time.Time) (int, error)
}

// Alerts creates and queries repository review alerts.
type Alerts interface {
	CreateAlert(ctx context.Context, a domain.RepositoryAlert) (domain.RepositoryAlert, error)
	GetAlert(ctx context.Context, alertID int64) (domain.RepositoryAlert, error)
	ListOpenAlertsForRepo(ctx context.Context, repoID int64) ([]domain.RepositoryAlert, error)
	ListOpenAlertsForOwner(ctx context.Context, ownerUserID int64) (map[int64][]domain.RepositoryAlert, error)
}

// AlertResolution resolves repository review alerts and checks dispute alert history.
type AlertResolution interface {
	ResolveAlert(ctx context.Context, alertID int64, resolvedBy, resolution string, now time.Time) (domain.RepositoryAlert, error)
	// ResolveOpenAlertsForRepo resolves open alerts of a repository, optionally limited to some kinds.
	ResolveOpenAlertsForRepo(ctx context.Context, repoID int64, resolvedBy, resolution string, kinds []string, now time.Time) (int, error)
	// HasDisputeAlertFor reports whether a dispute_unanswered alert already exists for this dispute timestamp.
	HasDisputeAlertFor(ctx context.Context, repoID int64, disputeAt time.Time) (bool, error)
}

// Governance manages reversible repository merges and mandates.
type Governance interface {
	MergeRepositories(ctx context.Context, ownerUserID, targetID, sourceID int64, mergedBy string, now time.Time) (domain.RepositoryMerge, error)
	UnmergeRepository(ctx context.Context, ownerUserID, sourceID int64, revertedBy string, now time.Time) (domain.RepositoryMerge, error)
	SetRepositoryMandate(ctx context.Context, m domain.RepositoryMandate) (domain.RepositoryMandate, error)
	RevokeRepositoryMandate(ctx context.Context, repoID int64, revokedBy string, now time.Time) (domain.RepositoryMandate, bool, error)
	GetActiveMandateForRepo(ctx context.Context, repoID int64) (*domain.RepositoryMandate, error)
	ListActiveMandatesForOwner(ctx context.Context, ownerUserID int64) (map[int64]domain.RepositoryMandate, error)
}

// Services manages published service CRUD, listing, and state/exposure updates.
type Services interface {
	CreatePublishedService(ctx context.Context, s domain.PublishedService) (domain.PublishedService, error)
	GetPublishedService(ctx context.Context, serviceID int64) (domain.PublishedService, error)
	ListPublishedServices(ctx context.Context, ownerUserID int64, repoID *int64, state string) ([]domain.PublishedService, error)
	UpdatePublishedServiceState(ctx context.Context, s domain.PublishedService) (domain.PublishedService, error)
	UpdatePublishedServiceExposure(ctx context.Context, serviceID int64, exp domain.ServiceExposure, measuredAt time.Time, measuredBy string, audit *domain.ServiceExposureAudit, now time.Time) (domain.PublishedService, error)
}

// ServiceAudiences queries team and liaison audiences for published services.
type ServiceAudiences interface {
	// ListPublishedServicesForAudiences returns published services targeting any of the team or
	// link audience targets (case-insensitive), optionally excluding one owner's services.
	ListPublishedServicesForAudiences(ctx context.Context, teamTargets, linkTargets []string, excludeOwnerUserID int64) ([]domain.PublishedService, error)
	// ListUserTeams returns the teams where the user is a non-guest member.
	ListUserTeams(ctx context.Context, userID int64) ([]domain.TeamInfo, error)
	// ListLiaisonAudiences returns the active team and link audience targets of a liaison session.
	ListLiaisonAudiences(ctx context.Context, sessionID int64, now time.Time) (teamTargets, linkTargets []string, err error)
}

// Spaces queries user-owned project spaces and ensures the default space exists.
type Spaces interface {
	EnsureDefaultSpace(ctx context.Context, ownerUserID int64, now time.Time) (domain.Space, error)
	ListSpaces(ctx context.Context, ownerUserID int64) ([]domain.Space, error)
	GetSpaceByKey(ctx context.Context, ownerUserID int64, key string) (domain.Space, error)
	SpaceKeyExists(ctx context.Context, ownerUserID int64, key string) (bool, error)
}

// SpaceMutations creates, renames, and deletes user-owned project spaces.
type SpaceMutations interface {
	CreateSpace(ctx context.Context, ownerUserID int64, key, label string, isDefault bool, now time.Time) (domain.Space, error)
	RenameSpace(ctx context.Context, ownerUserID int64, key, label string, now time.Time) (domain.Space, error)
	ListSpaceProjects(ctx context.Context, ownerUserID, spaceID int64) ([]domain.ProjectSpaceRef, error)
	DeleteSpaceAndReassignOrphans(ctx context.Context, ownerUserID, spaceID, defaultSpaceID int64, now time.Time) error
}

// Views provides read queries for project detail, mandate history, and sheet authors.
type Views interface {
	IsSessionLiaison(ctx context.Context, sessionID int64) (bool, error)
	ListProjectActiveAgents(ctx context.Context, repoDisplayName string, ownerUserID int64) ([]ActiveAgentRow, error)
	ListRepositoryMandateHistory(ctx context.Context, repositoryID, ownerUserID int64) ([]RepositoryMandateHistoryRow, error)
	ListRepositoryMergedSources(ctx context.Context, repositoryID, ownerUserID int64) ([]RepositoryMergedSourceRow, error)
	GetSheetVersionAuthors(ctx context.Context, versionID int64) (SheetVersionAuthorsRow, error)
}

// ViewLookups provides read queries for forge aliases, project machines, keys, alert diffs, and For You alerts.
type ViewLookups interface {
	ListForgeAliasesByOwner(ctx context.Context, ownerUserID int64) ([]domain.ForgeAliasRow, error)
	ListProjectMachines(ctx context.Context, platformAdmin bool, ownerUserID int64) ([]ProjectMachineRow, error)
	ListRepositoryKeysByIDs(ctx context.Context, repositoryIDs []int64) (map[int64]string, error)
	ListRepositoryAlertDiffs(ctx context.Context, alertIDs []int64) (map[int64][]byte, error)
	ListForYouOpenAlerts(ctx context.Context, ownerUserID int64) ([]ForYouOpenAlertRow, error)
}
