package launch

import (
	"context"
	"strings"
	"time"

	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	launchports "odea/server/internal/ports/launch"
	messagingports "odea/server/internal/ports/messaging"
	toolaccountsports "odea/server/internal/ports/toolaccounts"
)

func lot1aStores(repo *lot1aOrchRepo) Stores {
	if repo == nil {
		return Stores{}
	}
	return Stores{
		ToolAccounts:        repo,
		Quotas:              repo,
		Installations:       repo,
		Launches:            repo,
		LaunchApprovals:     repo,
		Actions:             repo,
		SpawnActions:        repo,
		Handoffs:            repo,
		WarmHibernateCancel: repo,
		ConnectorConfig:     repo,
		ToolConnections:     repo,
		Authz:               repo,
		ThreadZDR:           repo,
	}
}

func lot1aAccountStores(repo *lot1aOrchRepo) toolaccounts.Stores {
	if repo == nil {
		return toolaccounts.Stores{}
	}
	return toolaccounts.Stores{
		ToolAccounts:     repo,
		Quotas:           repo,
		Installations:    repo,
		InstallAccounts:  repo,
		MachineAccess:    repo,
		Launches:         repo,
		Actions:          repo,
		ConnectorConfig:  repo,
		InventoryChoices: repo,
		ToolConnections:  repo,
		LevelOverrides:   repo,
		Levels:           repo,
		LevelsPanel:      repo,
		ProjectMarks:     repo,
	}
}

type (
	sharedToolAccountRepository interface {
		launchports.ToolAccountRepository
		toolaccountsports.ToolAccountRepository
	}
	sharedQuotaArbitrationRepository interface {
		launchports.QuotaArbitrationRepository
		toolaccountsports.QuotaArbitrationRepository
	}
	sharedInstallationRepository interface {
		launchports.InstallationRepository
		toolaccountsports.InstallationRepository
	}
	sharedConnectorConfigRepository interface {
		launchports.ConnectorConfigRepository
		toolaccountsports.ConnectorConfigRepository
	}
	sharedToolConnectionRepository interface {
		launchports.ToolConnectionRepository
		toolaccountsports.ToolConnectionRepository
	}
	sharedActionRepository interface {
		launchports.ActionRepository
		toolaccountsports.ActionRepository
	}
	sharedLaunchRepository interface {
		launchports.LaunchRepository
		toolaccountsports.LaunchRepository
	}
	sharedDeliveryStateRepository interface {
		launchports.DeliveryStateRepository
		toolaccountsports.DeliveryStateRepository
	}
)

const keyedAccountID = int64(30)

type testMachines interface {
	launchports.MachineLookup
	toolaccountsports.MachineLookup
}

func newTestService(tx ports.TxManager, stores Stores, accountStores toolaccounts.Stores, machines testMachines,
	sessions launchports.SessionStore, messaging *messagingapp.Service, bus ports.EventBus, clk ports.Clock) *Service {
	accounts := toolaccounts.NewService(tx, accountStores, machines, sessions, bus, clk)
	return NewService(tx, stores, accounts, machines, sessions, messaging, bus, clk)
}

func setTestAccountStores(svc *Service, accountStores toolaccounts.Stores) {
	machines, _ := svc.machines.(testMachines)
	svc.accounts = toolaccounts.NewService(svc.tx, accountStores, machines, svc.sessions, svc.bus, svc.clock)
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
		stores.OpenRequests, _ = repo.(messagingports.ThreadOpenRequestsRepository)
		stores.Announcements, _ = repo.(messagingports.AnnouncementRepository)
		stores.Reactions, _ = repo.(messagingports.ReactionRepository)
		stores.Wakeups, _ = repo.(messagingports.WakeupRepository)
		stores.Receipts, _ = repo.(messagingports.ReceiptRepository)
		stores.MessageDelivery, _ = repo.(messagingports.MessageDeliveryRepository)
		stores.Conduct, _ = repo.(messagingports.GovernanceConductRepository)
		stores.Reminders, _ = repo.(messagingports.ReminderReader)
		stores.Decisions, _ = repo.(messagingports.DecisionRepository)
		stores.RequestDetail, _ = repo.(messagingports.RequestDetailRepository)
		stores.ThreadDecisions, _ = repo.(messagingports.ThreadDecisionsRepository)
		stores.ThreadMetadataActions, _ = repo.(messagingports.ThreadMetadataActionsRepository)
		stores.MessageHide, _ = repo.(messagingports.MessageHideRepository)
		stores.ThreadActivity, _ = repo.(messagingports.ThreadActivityRepository)
		stores.ThreadDetailData, _ = repo.(messagingports.ThreadDetailDataRepository)
		stores.ThreadTakeovers, _ = repo.(messagingports.ThreadTakeoverRepository)
		stores.ThreadListViewer, _ = repo.(messagingports.ThreadListViewerRepository)
		stores.ThreadListStats, _ = repo.(messagingports.ThreadListStatsRepository)
		stores.ThreadListBundle, _ = repo.(messagingports.ThreadListBundleRepository)
		stores.ThreadEntry, _ = repo.(messagingports.ThreadEntryRepository)
		stores.ThreadEntryRequests, _ = repo.(messagingports.ThreadEntryRequestsRepository)
		stores.ThreadSteps, _ = repo.(messagingports.ThreadStepRepository)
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
	_ toolaccountsports.LevelsPanelRepository          = (*lot1aOrchRepo)(nil)
	_ ports.ThreadZDRRepository                        = (*lot1aOrchRepo)(nil)
	_ ports.ThreadZDRRepository                        = (*lot1aMsgRepo)(nil)
	_ launchports.WarmHibernateCancellationRepository  = (*lot1aOrchRepo)(nil)
	_ launchports.AuthzRepository                      = (*lot1aOrchRepo)(nil)
	_ launchports.LaunchApprovalRepository             = (*lot1aOrchRepo)(nil)
	_ toolaccountsports.LevelOverrideRepository        = (*lot1aOrchRepo)(nil)
	_ toolaccountsports.OrchestrationLevelRepository   = (*lot1aOrchRepo)(nil)
	_ toolaccountsports.InstallationAccountsRepository = (*lot1aOrchRepo)(nil)
	_ ports.ProjectMarksRepository                     = (*lot1aOrchRepo)(nil)
	_ ports.PublicAgentNameResolver                    = (*lot1aMsgRepo)(nil)
)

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

func (r *lot1aOrchRepo) ListHiddenNewerModels(context.Context, int64) ([]domain.HiddenNewerModel, error) {
	return r.hidden, nil
}

func (r *lot1aOrchRepo) HideNewerModel(_ context.Context, _ int64, hidden domain.HiddenNewerModel, _ time.Time) error {
	r.hidden = append(r.hidden, hidden)
	return nil
}

func (r *lot1aOrchRepo) LoadThreadZDR(context.Context, int64, ports.ThreadZDRScope) (*domain.ThreadZDR, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) SilentlyCancelPendingHandoffNotes(context.Context, int64, domain.HandoffAbandonCause, string, time.Time) (int64, error) {
	return 0, nil
}

func (r *lot1aOrchRepo) HibernatedHandoffExists(_ context.Context, sessionID int64) (bool, error) {
	h, ok := r.handoffs[sessionID]
	return ok && h.State == domain.HandoffStateHibernated, nil
}

func (r *lot1aOrchRepo) DepositedHandoffExists(_ context.Context, sessionID int64) (bool, error) {
	h, ok := r.handoffs[sessionID]
	return ok && h.State == domain.HandoffStateNote && h.DepositedAt != nil, nil
}

func (r *lot1aOrchRepo) AbandonDepositedHandoff(_ context.Context, sessionID int64, _ domain.HandoffAbandonCause, reason string, now time.Time) (bool, error) {
	handoff, ok := r.handoffs[sessionID]
	if !ok || handoff.State != domain.HandoffStateNote || handoff.DepositedAt == nil {
		return false, nil
	}
	handoff.State = domain.HandoffStateAbandoned
	handoff.Reason = reason
	handoff.AbandonedAt = &now
	r.handoffs[sessionID] = handoff
	return true, nil
}

func (r *lot1aOrchRepo) AbandonHibernatedHandoff(_ context.Context, sessionID int64, _ domain.HandoffAbandonCause, reason string, now time.Time) (bool, error) {
	h, ok := r.handoffs[sessionID]
	if !ok || h.State != domain.HandoffStateHibernated {
		return false, nil
	}
	h.State, h.Reason, h.AbandonedAt = domain.HandoffStateAbandoned, reason, &now
	r.handoffs[sessionID] = h
	return true, nil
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
	return r.levelChoices, nil
}

func (r *lot1aOrchRepo) ListUserLevelModelChoicesByOwners(context.Context, []int64) (map[int64][]domain.LevelModelChoice, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) DeleteUserLevelOverrides(context.Context, int64, [][3]string) error {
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

func (r *lot1aOrchRepo) CountOpenSessionsByAccount(context.Context, int64) (map[int64]int, error) {
	return map[int64]int{}, nil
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

func (r *lot1aOrchRepo) ListProviderLastLaunches(context.Context, int64) ([]domain.ProviderLastLaunch, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) GetUserAutoSwitchOnUnavailable(context.Context, int64) (bool, error) {
	return false, nil
}

func (r *lot1aOrchRepo) LoadOwnerToolAccountData(context.Context, int64) (toolaccountsports.OwnerToolAccountData, error) {
	return toolaccountsports.OwnerToolAccountData{}, nil
}

func (r *lot1aMsgRepo) LoadThreadZDR(context.Context, int64, ports.ThreadZDRScope) (*domain.ThreadZDR, error) {
	return nil, nil
}

func (r *lot1aMsgRepo) ResolvePublicAgentNames(context.Context, []int64, map[int64]int64) map[int64]domain.PublicAgentName {
	return nil
}

func (r *lot1aMsgRepo) ResolveThreadAgentIDsByRefs(context.Context, int64, []string, []string) []int64 {
	return nil
}

type liveSessionEnv struct {
	ctx  context.Context
	now  time.Time
	repo *lot1aOrchRepo
	sess domain.SessionDetail
	svc  *Service
}

func newLiveSessionEnv() *liveSessionEnv {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	paid := int64(10)
	repo := &lot1aOrchRepo{
		installations: []domain.Installation{{
			ID: 1, MachineID: 10, MachineName: "devbox", Tool: "claude-code", ToolAccountID: &paid,
			Capabilities: []byte(`{"state":"confirmed"}`),
		}},
		toolAccounts: []domain.ToolAccount{
			{ID: paid, OwnerUserID: 1, Provider: "anthropic", Label: "Claude", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierPaid},
			{ID: keyedAccountID, OwnerUserID: 1, Provider: "anthropic", Label: "Work key", Key: "anthropic:api:0011", Type: domain.AccountTypeAPI, BillingTier: domain.BillingTierPaid},
		},
	}
	sess := domain.SessionDetail{
		Session:   domain.Session{ID: 601, AgentID: 11, Code: "s601w", Adapter: "claude-code", LastSeenAt: now},
		AgentName: "dev", AgentType: "claude-code", MachineID: 10, MachineName: "devbox", OwnerUserID: 1,
	}
	machines := &lot1aMachineRepo{machines: map[string]domain.Machine{"devbox": {ID: 10, OwnerUserID: 1, Name: "devbox"}}}
	sessions := &lot1aSessionRepo{sessions: map[int64]domain.SessionDetail{sess.ID: sess}}
	svc := newTestService(stubTxManager{}, lot1aStores(repo), lot1aAccountStores(repo), machines, sessions, nil, &recordingEventBus{}, &stubClock{now: now})
	return &liveSessionEnv{ctx: context.Background(), now: now, repo: repo, sess: sess, svc: svc}
}

func levelsPanelWindow(account int64, scope, name string, used float64, measured time.Time, resetIn time.Duration) domain.QuotaWindow {
	reset := measured.Add(resetIn)
	return domain.QuotaWindow{
		ToolAccountID: account, Scope: scope, WindowName: name,
		Utilization: &used, ResetsAt: &reset, MeasuredAt: measured,
	}
}
