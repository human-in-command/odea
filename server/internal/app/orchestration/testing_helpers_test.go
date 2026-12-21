package orchestration

import (
	"context"
	"strings"
	"time"

	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	messagingports "odea/server/internal/ports/messaging"
	orchestrationports "odea/server/internal/ports/orchestration"
)

type testAllOrchestrationPorts interface {
	orchestrationports.ToolAccountRepository
	orchestrationports.InstallationRepository
	orchestrationports.InstallationAccountsRepository
	orchestrationports.LaunchRepository
	orchestrationports.LaunchApprovalRepository
	orchestrationports.ActionRepository
	orchestrationports.HandoffRepository
	orchestrationports.HandoffCoreRepository
	orchestrationports.HandoffContextRepository
	orchestrationports.HandoffReminderRepository
	orchestrationports.WarmHibernateHandoffRepository
	orchestrationports.ConnectorConfigRepository
	orchestrationports.ConnectorBatchRepository
	orchestrationports.PermissionRepository
	orchestrationports.PermissionWaitRepository
	orchestrationports.PermissionRequestLifecycleRepository
	orchestrationports.ReconnectRepository
	orchestrationports.MachineTokenRepository
	orchestrationports.DeliveryRepository
	orchestrationports.ConnectorDeliveryParityRepository
	orchestrationports.SecretReceiptRepository
	orchestrationports.CompactionLifecycleRepository
	orchestrationports.OrchestrationLevelRepository
	orchestrationports.LevelsPanelRepository
	orchestrationports.AuthzRepository
	orchestrationports.RoutingRepository
	orchestrationports.AccountMergeRepository
	ports.ProjectMarksRepository
	ports.ThreadZDRRepository
}

// newTestService wires Service with every orchestration port implemented by repo.
func newTestService(
	tx ports.TxManager,
	repo any,
	machines orchestrationports.MachineLookup,
	sessions orchestrationports.SessionStore,
	messaging *messagingapp.Service,
	bus ports.EventBus,
	clk ports.Clock,
) *Service {
	var stores Stores
	if repo != nil {
		stores.ToolAccounts, _ = repo.(orchestrationports.ToolAccountRepository)
		stores.Installations, _ = repo.(orchestrationports.InstallationRepository)
		stores.InstallAccounts, _ = repo.(orchestrationports.InstallationAccountsRepository)
		stores.Launches, _ = repo.(orchestrationports.LaunchRepository)
		stores.LaunchApprovals, _ = repo.(orchestrationports.LaunchApprovalRepository)
		stores.Actions, _ = repo.(orchestrationports.ActionRepository)
		stores.Handoffs, _ = repo.(orchestrationports.HandoffRepository)
		stores.HandoffCore, _ = repo.(orchestrationports.HandoffCoreRepository)
		stores.HandoffContext, _ = repo.(orchestrationports.HandoffContextRepository)
		stores.HandoffReminders, _ = repo.(orchestrationports.HandoffReminderRepository)
		stores.WarmHibernate, _ = repo.(orchestrationports.WarmHibernateHandoffRepository)
		stores.ConnectorConfig, _ = repo.(orchestrationports.ConnectorConfigRepository)
		stores.ConnectorBatch, _ = repo.(orchestrationports.ConnectorBatchRepository)
		stores.Permissions, _ = repo.(orchestrationports.PermissionRepository)
		stores.PermissionWaits, _ = repo.(orchestrationports.PermissionWaitRepository)
		stores.PermissionLifecycle, _ = repo.(orchestrationports.PermissionRequestLifecycleRepository)
		stores.Reconnect, _ = repo.(orchestrationports.ReconnectRepository)
		stores.MachineTokens, _ = repo.(orchestrationports.MachineTokenRepository)
		stores.Delivery, _ = repo.(orchestrationports.DeliveryRepository)
		stores.DeliveryParity, _ = repo.(orchestrationports.ConnectorDeliveryParityRepository)
		stores.Secrets, _ = repo.(orchestrationports.SecretReceiptRepository)
		stores.Compactions, _ = repo.(orchestrationports.CompactionLifecycleRepository)
		stores.Levels, _ = repo.(orchestrationports.OrchestrationLevelRepository)
		stores.LevelsPanel, _ = repo.(orchestrationports.LevelsPanelRepository)
		stores.Authz, _ = repo.(orchestrationports.AuthzRepository)
		stores.Routing, _ = repo.(orchestrationports.RoutingRepository)
		stores.AccountMerge, _ = repo.(orchestrationports.AccountMergeRepository)
		stores.ProjectMarks, _ = repo.(ports.ProjectMarksRepository)
		stores.ThreadZDR, _ = repo.(ports.ThreadZDRRepository)
	}
	return NewService(tx, stores, machines, sessions, messaging, bus, clk)
}

func newTestMessagingService(tx ports.TxManager, repo any, auth messagingports.UserLookup, bus ports.EventBus, clk ports.Clock) *messagingapp.Service {
	var stores messagingapp.Stores
	if repo != nil {
		stores.TeamMembership, _ = repo.(messagingports.TeamMembershipRepository)
		stores.ThreadGrants, _ = repo.(messagingports.ThreadGrantRepository)
		stores.Availability, _ = repo.(messagingports.AvailabilityRepository)
		stores.AgentResolution, _ = repo.(messagingports.AgentResolutionRepository)
		stores.AgentIdentity, _ = repo.(messagingports.AgentIdentityRepository)
		stores.PendingInvites, _ = repo.(messagingports.PendingAgentInviteRepository)
		stores.OfflineInvitations, _ = repo.(messagingports.OfflineInvitationRepository)
		stores.ThreadQueries, _ = repo.(messagingports.ThreadQueryRepository)
		stores.ThreadWrites, _ = repo.(messagingports.ThreadWriteRepository)
		stores.ThreadLifecycle, _ = repo.(messagingports.ThreadLifecycleRepository)
		stores.ParticipantReads, _ = repo.(messagingports.ParticipantReadRepository)
		stores.ParticipantWrites, _ = repo.(messagingports.ParticipantWriteRepository)
		stores.MessageReads, _ = repo.(messagingports.MessageReadRepository)
		stores.MessageWrites, _ = repo.(messagingports.MessageWriteRepository)
		stores.Requests, _ = repo.(messagingports.RequestRepository)
		stores.Announcements, _ = repo.(messagingports.AnnouncementRepository)
		stores.Reactions, _ = repo.(messagingports.ReactionRepository)
		stores.Wakeups, _ = repo.(messagingports.WakeupRepository)
		stores.Receipts, _ = repo.(messagingports.ReceiptRepository)
		stores.MessageDelivery, _ = repo.(messagingports.MessageDeliveryRepository)
		stores.Conduct, _ = repo.(messagingports.GovernanceConductRepository)
		stores.Decisions, _ = repo.(messagingports.DecisionRepository)
		stores.RequestDetail, _ = repo.(messagingports.RequestDetailRepository)
		stores.ThreadDecisions, _ = repo.(messagingports.ThreadDecisionsRepository)
		stores.ThreadMetadataActions, _ = repo.(messagingports.ThreadMetadataActionsRepository)
		stores.MessageHide, _ = repo.(messagingports.MessageHideRepository)
		stores.ThreadActivity, _ = repo.(messagingports.ThreadActivityRepository)
		stores.ThreadDetailData, _ = repo.(messagingports.ThreadDetailDataRepository)
		stores.ThreadListViewer, _ = repo.(messagingports.ThreadListViewerRepository)
		stores.ThreadListStats, _ = repo.(messagingports.ThreadListStatsRepository)
		stores.ThreadEntry, _ = repo.(messagingports.ThreadEntryRepository)
		stores.ThreadEntryRequests, _ = repo.(messagingports.ThreadEntryRequestsRepository)
		stores.ThreadMandate, _ = repo.(messagingports.ThreadMandateRepository)
		stores.ThreadIdentities, _ = repo.(messagingports.ThreadIdentityLookupRepository)
		stores.ThreadInvites, _ = repo.(messagingports.ThreadInvitesDeliveryRepository)
		stores.ThreadMessagesContext, _ = repo.(messagingports.ThreadMessagesContextRepository)
		stores.MessagePayloadData, _ = repo.(messagingports.MessagePayloadDataRepository)
		stores.ThreadRead, _ = repo.(messagingports.ThreadReadRepository)
		stores.ThreadView, _ = repo.(messagingports.ThreadViewRepository)
		stores.UIPostRecipient, _ = repo.(messagingports.UIPostRecipientRepository)
		stores.UIPostContext, _ = repo.(messagingports.UIPostContextRepository)
		stores.PublicAgentNames, _ = repo.(ports.PublicAgentNameResolver)
		stores.ThreadZDR, _ = repo.(ports.ThreadZDRRepository)
	}
	return messagingapp.NewService(tx, stores, auth, bus, clk)
}

type stubTxManager struct{}

func (stubTxManager) WithinTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	return fn(ctx)
}

func (stubTxManager) WithinTxOptions(ctx context.Context, _ ports.TxOptions, fn func(txCtx context.Context) error) error {
	return fn(ctx)
}

type stubClock struct {
	now time.Time
}

func (c *stubClock) Now() time.Time { return c.now }

type recordingEventBus struct {
	events []ports.Event
}

func (b *recordingEventBus) Publish(_ context.Context, channel string, ev ports.Event) error {
	ev.Channel = channel
	b.events = append(b.events, ev)
	return nil
}

func (b *recordingEventBus) Subscribe(_ context.Context, _ ...string) (ports.Subscription, error) {
	return nil, nil
}

var (
	_ orchestrationports.ConnectorBatchRepository             = (*lot1aOrchRepo)(nil)
	_ orchestrationports.ConnectorDeliveryParityRepository    = (*lot1aOrchRepo)(nil)
	_ orchestrationports.CompactionLifecycleRepository        = (*lot1aOrchRepo)(nil)
	_ orchestrationports.LevelsPanelRepository                = (*lot1aOrchRepo)(nil)
	_ orchestrationports.PermissionWaitRepository             = (*lot1aOrchRepo)(nil)
	_ orchestrationports.PermissionRequestLifecycleRepository = (*lot1aOrchRepo)(nil)
	_ ports.ThreadZDRRepository                               = (*lot1aOrchRepo)(nil)
	_ ports.ThreadZDRRepository                               = (*lot1aMsgRepo)(nil)
	_ orchestrationports.HandoffRepository                    = (*lot1aOrchRepo)(nil)
	_ orchestrationports.WarmHibernateHandoffRepository       = (*lot1aOrchRepo)(nil)
	_ orchestrationports.AuthzRepository                      = (*lot1aOrchRepo)(nil)
	_ orchestrationports.LaunchApprovalRepository             = (*lot1aOrchRepo)(nil)
	_ orchestrationports.OrchestrationLevelRepository         = (*lot1aOrchRepo)(nil)
	_ orchestrationports.InstallationAccountsRepository       = (*lot1aOrchRepo)(nil)
	_ ports.ProjectMarksRepository                            = (*lot1aOrchRepo)(nil)
	_ orchestrationports.SecretReceiptRepository              = (*lot1aOrchRepo)(nil)
	_ ports.PublicAgentNameResolver                           = (*lot1aMsgRepo)(nil)
)

// --- *lot1aOrchRepo ---

func (r *lot1aOrchRepo) GetConnectorSessionGuards(_ context.Context, sessionIDs []int64) (map[int64]orchestrationports.ConnectorSessionGuard, error) {
	var machineID int64
	if len(r.installations) > 0 {
		machineID = r.installations[0].MachineID
	}
	out := make(map[int64]orchestrationports.ConnectorSessionGuard, len(sessionIDs))
	for _, id := range sessionIDs {
		out[id] = orchestrationports.ConnectorSessionGuard{SessionID: id, MachineID: machineID}
	}
	return out, nil
}

func (r *lot1aOrchRepo) UpsertSessionMetricsBatch(ctx context.Context, recs []domain.SessionMetricRecord) error {
	for _, rec := range recs {
		if err := r.UpsertSessionMetrics(ctx, rec); err != nil {
			return err
		}
	}
	return nil
}

func (r *lot1aOrchRepo) UpsertActivityMinutesBatch(context.Context, []domain.ActivityMinuteRecord) error {
	return nil
}

func (r *lot1aOrchRepo) GetSessionContextUsed(context.Context, int64) (*int, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) CompleteOpenCompactionsForSession(context.Context, int64, int, int, time.Time) ([]int64, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) ListQuotaHistorySince(context.Context, int64, time.Time) ([]domain.QuotaWindow, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) ListRecentLaunches(context.Context, int64, int) ([]domain.LevelsPanelLaunch, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) ListRecentHandoffs(context.Context, int64, int) ([]domain.LevelsPanelHandoff, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) ListOpenSessionModels(context.Context, int64) ([]domain.LevelsPanelSession, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) LockSessionRow(context.Context, int64) error { return nil }

func (r *lot1aOrchRepo) ListOpenPermissionWaits(context.Context, int64) ([]domain.OpenPermissionWait, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) PermissionWaitExistsForKey(context.Context, int64, string) (bool, error) {
	return false, nil
}

func (r *lot1aOrchRepo) CreatePermissionWait(context.Context, int64, string, *domain.PermissionBlock, time.Time) (int64, error) {
	return 0, nil
}

func (r *lot1aOrchRepo) SetPermissionWaitDescription(context.Context, int64, *domain.PermissionBlock) error {
	return nil
}

func (r *lot1aOrchRepo) ClosePermissionWait(context.Context, int64, string, map[string]any, time.Time) (bool, error) {
	return false, nil
}

func (r *lot1aOrchRepo) ListOpenPermissionRequestsForSession(context.Context, int64) ([]domain.PermissionRequest, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) MarkPermissionRequestDelivered(context.Context, string, time.Time) (bool, error) {
	return false, nil
}

func (r *lot1aOrchRepo) LoadThreadZDR(context.Context, int64, ports.ThreadZDRScope) (*domain.ThreadZDR, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) BuildSessionThreadInventory(context.Context, int64, int64, time.Time) ([]domain.HandoffThreadInventory, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) ListAliveSpawnedSessions(context.Context, int64) ([]domain.HandoffLaunchedSession, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) GetSessionLastSpawnAction(context.Context, int64) (*domain.Action, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) GetSessionHandoffMetadata(context.Context, int64) (string, string, *int64, error) {
	return "", "", nil, nil
}

func (r *lot1aOrchRepo) AbandonHandoff(context.Context, int64, string, time.Time) (bool, error) {
	return false, nil
}

func (r *lot1aOrchRepo) SilentlyCancelPendingHandoffNotes(context.Context, int64, string, time.Time) (int64, error) {
	return 0, nil
}

func (r *lot1aOrchRepo) UpdateHandoffParameters(context.Context, int64, []byte) error {
	return nil
}

func (r *lot1aOrchRepo) SetHandoffEnd(context.Context, int64, string, *int64) error {
	return nil
}

func (r *lot1aOrchRepo) SetHandoffPendingEnd(context.Context, int64, time.Time) error {
	return nil
}

func (r *lot1aOrchRepo) TakePendingHandoffEnd(context.Context, int64) (bool, error) {
	return false, nil
}

func (r *lot1aOrchRepo) GetPendingEndHandoffBySession(context.Context, int64) (domain.Handoff, error) {
	return domain.Handoff{}, domain.ErrNotFound
}

func (r *lot1aOrchRepo) GetHandoffReturnTimestamp(context.Context, int64) (*time.Time, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) GetSuccessorRecentReturn(context.Context, int64) (*time.Time, *time.Time, error) {
	return nil, nil, nil
}

func (r *lot1aOrchRepo) ListSilentDoneHandoffsByOwner(context.Context, int64, time.Time) ([]domain.Handoff, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) UpdateHandoffNoteAndHibernate(context.Context, int64, string, time.Time) (domain.Handoff, error) {
	return domain.Handoff{}, nil
}

func (r *lot1aOrchRepo) ListHibernatedHandoffIDsForThread(context.Context, int64, *int64) ([]int64, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) ClaimHibernatedHandoffForLaunch(context.Context, int64, time.Time) (domain.Handoff, error) {
	return domain.Handoff{}, nil
}

func (r *lot1aOrchRepo) HibernatedHandoffExists(_ context.Context, sessionID int64) (bool, error) {
	h, ok := r.handoffs[sessionID]
	return ok && h.State == domain.HandoffStateHibernated, nil
}

func (r *lot1aOrchRepo) AbandonHibernatedHandoff(_ context.Context, sessionID int64, reason string, now time.Time) (bool, error) {
	h, ok := r.handoffs[sessionID]
	if !ok || h.State != domain.HandoffStateHibernated {
		return false, nil
	}
	h.State, h.Reason, h.AbandonedAt = domain.HandoffStateAbandoned, reason, &now
	r.handoffs[sessionID] = h
	return true, nil
}

func (r *lot1aOrchRepo) SetHandoffLaunchAction(context.Context, int64, int64) (domain.Handoff, error) {
	return domain.Handoff{}, nil
}

func (r *lot1aOrchRepo) PostHandoffStageLines(context.Context, int64, string, []byte, time.Time) ([]domain.HandoffTransferredThread, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) GetLaunchApproval(context.Context, int64, int64, *int64) (domain.LaunchApproval, error) {
	return domain.LaunchApproval{}, nil
}

func (r *lot1aOrchRepo) ConsumeLaunchApproval(context.Context, int64, string, *int64, *int64, *int64, *int64, time.Time) (bool, error) {
	return true, nil
}

func (r *lot1aOrchRepo) ListUserLevelOverrides(context.Context, int64) ([]domain.UserLevelOverride, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) ListUserLevelOverridesByOwners(context.Context, []int64) (map[int64][]domain.UserLevelOverride, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) ListUserLevelModelChoices(context.Context, int64) ([]domain.LevelModelChoice, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) ListUserLevelModelChoicesByOwners(context.Context, []int64) (map[int64][]domain.LevelModelChoice, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) UpsertUserLevelOverrides(context.Context, int64, []domain.UserLevelOverride, [][3]string, time.Time) error {
	return nil
}

func (r *lot1aOrchRepo) RecordArbitrationDecision(context.Context, domain.ArbitrationAuditEntry) error {
	return nil
}

func (r *lot1aOrchRepo) UpsertInstallationAccount(context.Context, domain.InstallationAccount) error {
	return nil
}

func (r *lot1aOrchRepo) SyncInstallationAccounts(context.Context, int64, []domain.InstallationAccount) error {
	return nil
}

func (r *lot1aOrchRepo) ListInstallationAccountsByInstallationIDs(context.Context, []int64) (map[int64][]domain.InstallationAccount, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) ListOpenSessionsForArbitration(context.Context, int64) ([]domain.ArbitrationSession, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) FindAliveChainLaunch(_ context.Context, _ domain.RequesterKind, _, _ *int64, _ int64, _ string, _ time.Time) (domain.Action, bool, error) {
	if r.aliveChainLaunch != nil {
		return *r.aliveChainLaunch, true, nil
	}
	return domain.Action{}, false, nil
}

func (r *lot1aOrchRepo) UpsertToolAccount(_ context.Context, acc domain.ToolAccount) (domain.ToolAccount, error) {
	return acc, nil
}

func (r *lot1aOrchRepo) GetToolAccountByOwnerAndProvider(_ context.Context, _ int64, provider string) (domain.ToolAccount, error) {
	for _, a := range r.toolAccounts {
		if strings.EqualFold(strings.TrimSpace(a.Provider), strings.TrimSpace(provider)) {
			return a, nil
		}
	}
	return domain.ToolAccount{}, domain.ErrNotFound
}

func (r *lot1aOrchRepo) GetMachineOwnership(_ context.Context, machineID int64) (int64, bool, error) {
	return 1, false, nil
}

func (r *lot1aOrchRepo) LoadMarkedProjects(context.Context, int64) (*domain.ProjectIndex, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) LoadSessionProjectInput(context.Context, int64) (domain.SessionProjectInput, error) {
	return domain.SessionProjectInput{}, nil
}

func (r *lot1aOrchRepo) UpdateDeliveryBlockageOnly(context.Context, int64, string, time.Time) error {
	return nil
}

func (r *lot1aOrchRepo) GetMaxDeliveryIDs(context.Context) (int64, int64, error) {
	return 0, 0, nil
}

func (r *lot1aOrchRepo) GetSessionSuccessorID(context.Context, int64) (*int64, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) HasOtherDeliveryClaimSince(context.Context, int64, time.Time, []int64) (bool, error) {
	return false, nil
}

func (r *lot1aOrchRepo) MarkSecretsReceivedUpTo(context.Context, int64, int64, time.Time) ([]int64, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) ListProviderLastLaunches(context.Context, int64) ([]domain.ProviderLastLaunch, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) GetUserAutoSwitchOnUnavailable(context.Context, int64) (bool, error) {
	return false, nil
}

func (r *lot1aOrchRepo) LoadOwnerToolAccountData(context.Context, int64) (orchestrationports.OwnerToolAccountData, error) {
	return orchestrationports.OwnerToolAccountData{}, nil
}

func (r *lot1aOrchRepo) ResolveHandoffOriginalContext(context.Context, int64) (string, string, error) {
	return "", "", nil
}

func (r *lot1aOrchRepo) RecordHandoffNoteSignal(context.Context, int64, int64) error {
	return nil
}

func (r *lot1aOrchRepo) ListHandoffNoteReminderCandidates(context.Context) ([]domain.HandoffNoteReminderCandidate, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) ClaimHandoffNoteReminder(context.Context, int64, time.Time, time.Time) (domain.Handoff, bool, error) {
	return domain.Handoff{}, false, nil
}

// --- *lot1aMsgRepo ---

func (r *lot1aMsgRepo) LoadThreadZDR(context.Context, int64, ports.ThreadZDRScope) (*domain.ThreadZDR, error) {
	return nil, nil
}

func (r *lot1aMsgRepo) ResolvePublicAgentNames(context.Context, []int64, map[int64]int64) map[int64]domain.PublicAgentName {
	return nil
}

func (r *lot1aMsgRepo) ResolveThreadAgentIDsByRefs(context.Context, int64, []string, []string) []int64 {
	return nil
}
