package worker

import (
	"context"
	"log/slog"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	workerports "odea/server/internal/ports/worker"
)

func boolPtr(v bool) *bool { return &v }

func newTestService(
	tx ports.TxManager,
	stores Stores,
	bus ports.EventBus,
	ephemeral interface {
		ports.PresenceStore
		ports.KVStore
		ports.ExpiryPurger
	},
	clk ports.Clock,
	logger *slog.Logger,
	cfg Config,
) *Service {
	return NewService(tx, stores, bus, ephemeral, clk, logger, cfg)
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

type stubWorkerRepo struct {
	owners        []int64
	autoSwitch    map[int64]bool
	toolAccounts  map[int64][]domain.ToolAccount
	quotas        map[int64][]domain.QuotaWindow
	installations map[int64][]domain.Installation
	creditSess    map[int64][]workerports.CreditSession

	threadless            []workerports.ThreadlessSession
	activeThreadSessionID map[int64]bool
	endPromptAt           map[int64]*time.Time
	clearActiveCalls      int

	pendingEnds []workerports.PendingHandoffEnd

	spawnActions map[int64]domain.Action
	actions      []domain.Action
	handoffs     []domain.Handoff
	rescueCalls  []int64
	sysMessages  []string
	breadcrumbs  []string
	nextActionID int64
	nextMsgID    int64
}

func (r *stubWorkerRepo) stores() Stores {
	return Stores{
		Locks:              r,
		ThreadOutputs:      r,
		Actions:            r,
		CreditRead:         r,
		CreditOwnerConfig:  r,
		CreditArbitration:  r,
		CreditRescue:       r,
		CreditHandoffCtx:   r,
		ThreadlessSessions: r,
		HandoffSweep:       r,
		Cleanup:            r,
		ProjectMarks:       r,
		ThreadZDR:          r,
	}
}

func (r *stubWorkerRepo) WithAdvisoryLock(ctx context.Context, _ int64, fn func(ctx context.Context) error) (bool, error) {
	return true, fn(ctx)
}

func (r *stubWorkerRepo) InsertSystemMessage(_ context.Context, _ int64, content, event string, _ []byte, _, _ *int64, _ time.Time) (int64, bool, error) {
	r.nextMsgID++
	r.sysMessages = append(r.sysMessages, event+":"+content)
	return r.nextMsgID, true, nil
}

func (r *stubWorkerRepo) GetThreadAudience(_ context.Context, _ int64) (workerports.ThreadAudience, error) {
	return workerports.ThreadAudience{}, nil
}

func (r *stubWorkerRepo) InsertBreadcrumb(_ context.Context, _ int64, _, _ *int64, kind, line string, _ *int64, _ time.Time) (int64, error) {
	r.breadcrumbs = append(r.breadcrumbs, kind+":"+line)
	return int64(len(r.breadcrumbs)), nil
}

func (r *stubWorkerRepo) ListWakeupsOnClosedThreads(context.Context) ([]workerports.WakeupRow, error) {
	return nil, nil
}

func (r *stubWorkerRepo) ClaimDueWakeups(context.Context, time.Time, int) ([]workerports.WakeupRow, error) {
	return nil, nil
}

func (r *stubWorkerRepo) ListGatewaysToWatch(context.Context, time.Time, time.Time) ([]workerports.GatewayRow, error) {
	return nil, nil
}

func (r *stubWorkerRepo) ListPendingSecrets(context.Context) ([]workerports.SecretCandidate, error) {
	return nil, nil
}

func (r *stubWorkerRepo) ListToolAccountOwners(_ context.Context) ([]int64, error) {
	return r.owners, nil
}

func (r *stubWorkerRepo) GetOwnerAutoSwitchOnUnavailable(_ context.Context, ownerID int64) (bool, error) {
	return r.autoSwitch[ownerID], nil
}

func (r *stubWorkerRepo) ListRecentProviderLaunchOutcomes(context.Context, int64, time.Time) ([]domain.ProviderLaunchOutcome, error) {
	return nil, nil
}

func (r *stubWorkerRepo) ListOwnerToolAccounts(_ context.Context, ownerID int64) ([]domain.ToolAccount, error) {
	return r.toolAccounts[ownerID], nil
}

func (r *stubWorkerRepo) ListOwnerQuotas(_ context.Context, ownerID int64) ([]domain.QuotaWindow, error) {
	return r.quotas[ownerID], nil
}

func (r *stubWorkerRepo) ListOwnerInstallations(_ context.Context, ownerID int64) ([]domain.Installation, error) {
	return r.installations[ownerID], nil
}

func (r *stubWorkerRepo) ListUserLevelOverrides(context.Context, int64) ([]domain.UserLevelOverride, error) {
	return nil, nil
}

func (r *stubWorkerRepo) ListUserLevelModelChoices(context.Context, int64) ([]domain.LevelModelChoice, error) {
	return nil, nil
}

func (r *stubWorkerRepo) ListHeldMessages(context.Context, int64, time.Time) (map[int64]workerports.HeldMessages, error) {
	return nil, nil
}

func (r *stubWorkerRepo) ListOpenCreditSessions(_ context.Context, ownerID int64, _ time.Time) ([]workerports.CreditSession, error) {
	return r.creditSess[ownerID], nil
}

func (r *stubWorkerRepo) ListRecentCreditSwitches(context.Context, int64, time.Time) ([]domain.RecentCreditSwitch, error) {
	return nil, nil
}

func (r *stubWorkerRepo) CreditPauseNoticeAlreadyPosted(context.Context, int64, string, string) (bool, error) {
	return false, nil
}

func (r *stubWorkerRepo) ListProviderLastLaunches(context.Context, int64) ([]domain.ProviderLastLaunch, error) {
	return nil, nil
}

func (r *stubWorkerRepo) ListOpenSessionsForArbitration(context.Context, int64) ([]domain.ArbitrationSession, error) {
	return nil, nil
}

func (r *stubWorkerRepo) ListInventoryChoicesByMachine(context.Context, int64) ([]domain.InventoryChoice, error) {
	return nil, nil
}

func (r *stubWorkerRepo) CountLaterThreadLaunches(context.Context, int64, int64, string, time.Time, int64) (int, error) {
	return 0, nil
}

func (r *stubWorkerRepo) ListLineageLeftAccounts(context.Context, int64, time.Time) ([]domain.LeftAccount, error) {
	return nil, nil
}

func (r *stubWorkerRepo) SetSessionTurnWait(context.Context, int64, time.Time) error {
	return nil
}

func (r *stubWorkerRepo) ClearSessionTurnCut(context.Context, int64) error {
	return nil
}

func (r *stubWorkerRepo) CreateAutoHandoff(_ context.Context, h domain.Handoff) (domain.Handoff, error) {
	h.ID = int64(len(r.handoffs) + 1)
	r.handoffs = append(r.handoffs, h)
	return h, nil
}

func (r *stubWorkerRepo) UpdateHandoffRescueLaunch(_ context.Context, handoffID int64, _ string, _ int64, _ time.Time) (bool, error) {
	r.rescueCalls = append(r.rescueCalls, handoffID)
	return true, nil
}

func (r *stubWorkerRepo) ResolveHandoffLastKnownNote(context.Context, int64) (string, time.Time, error) {
	return "", time.Time{}, nil
}

func (r *stubWorkerRepo) ResolveHandoffOriginalContext(context.Context, int64) (string, string, error) {
	return "", "", nil
}

func (r *stubWorkerRepo) BuildSessionThreadInventory(context.Context, int64, int64, time.Time) ([]domain.HandoffThreadInventory, error) {
	return nil, nil
}

func (r *stubWorkerRepo) ListAliveSpawnedSessions(context.Context, int64) ([]domain.HandoffLaunchedSession, int, error) {
	return nil, 0, nil
}

func (r *stubWorkerRepo) TakesPartInTeamThread(context.Context, int64) (bool, error) {
	return false, nil
}

func (r *stubWorkerRepo) CreateWorkerAction(_ context.Context, a domain.Action) (domain.Action, error) {
	r.nextActionID++
	if a.ID == 0 {
		a.ID = r.nextActionID
	}
	r.actions = append(r.actions, a)
	return a, nil
}

func (r *stubWorkerRepo) FindSpawnActionForSession(_ context.Context, sessionID, _ int64, _ string) (domain.Action, error) {
	if act, ok := r.spawnActions[sessionID]; ok {
		return act, nil
	}
	return domain.Action{}, domain.ErrNotFound
}

func (r *stubWorkerRepo) ListThreadlessSessions(_ context.Context) ([]workerports.ThreadlessSession, error) {
	var out []workerports.ThreadlessSession
	for _, ts := range r.threadless {
		if r.activeThreadSessionID[ts.SessionID] {
			continue
		}
		if t, ok := r.endPromptAt[ts.SessionID]; ok {
			ts.WithoutThreadWarnedAt = t
		}
		out = append(out, ts)
	}
	return out, nil
}

func (r *stubWorkerRepo) SetSessionWithoutThreadWarnedAt(_ context.Context, sessionID int64, now time.Time) (bool, error) {
	if r.endPromptAt == nil {
		r.endPromptAt = make(map[int64]*time.Time)
	}
	if r.endPromptAt[sessionID] != nil {
		return false, nil
	}
	ts := now
	r.endPromptAt[sessionID] = &ts
	return true, nil
}

func (r *stubWorkerRepo) ClearSessionWithoutThreadWarnedAt(_ context.Context, sessionID int64) error {
	if r.endPromptAt != nil {
		r.endPromptAt[sessionID] = nil
	}
	return nil
}

func (r *stubWorkerRepo) ClearWithoutThreadWarnedForActiveThreadSessions(_ context.Context) error {
	r.clearActiveCalls++
	for sid, active := range r.activeThreadSessionID {
		if active && r.endPromptAt != nil {
			r.endPromptAt[sid] = nil
		}
	}
	return nil
}

func (r *stubWorkerRepo) ListSilentLaunches(context.Context, time.Time, time.Time) ([]workerports.SilentLaunch, error) {
	return nil, nil
}

func (r *stubWorkerRepo) ListPendingFilings(context.Context, time.Time) ([]workerports.PendingFiling, error) {
	return nil, nil
}

func (r *stubWorkerRepo) ListWarmHibernateCandidates(context.Context) ([]workerports.WarmHibernateCandidateRow, error) {
	return nil, nil
}

func (r *stubWorkerRepo) ListThreadsDueForColdClose(context.Context, time.Time) ([]workerports.FreshnessThread, error) {
	return nil, nil
}

func (r *stubWorkerRepo) ListThreadPresenceFacts(context.Context, int64) ([]workerports.ThreadPresence, error) {
	return nil, nil
}

func (r *stubWorkerRepo) ListThreadsDueForArchive(context.Context, time.Time) ([]workerports.FreshnessThread, error) {
	return nil, nil
}

func (r *stubWorkerRepo) ExpireIdleSessions(context.Context, time.Time, map[string]time.Time, time.Time) ([]workerports.ExpiredSession, error) {
	return nil, nil
}

func (r *stubWorkerRepo) ListOpenActions(context.Context) ([]workerports.OrphanAction, error) {
	return nil, nil
}

func (r *stubWorkerRepo) FailOrphanAction(context.Context, int64, string, []byte, time.Time) (bool, error) {
	return false, nil
}

func (r *stubWorkerRepo) ListActiveHandoffs(_ context.Context) ([]workerports.ActiveHandoff, error) {
	return nil, nil
}

func (r *stubWorkerRepo) AbandonHandoff(context.Context, int64, domain.HandoffAbandonCause, string, time.Time) (bool, error) {
	return false, nil
}

func (r *stubWorkerRepo) SilentlyCancelHandoff(context.Context, int64, domain.HandoffAbandonCause, string, time.Time) (bool, error) {
	return false, nil
}

func (r *stubWorkerRepo) ListPendingHandoffEnds(_ context.Context) ([]workerports.PendingHandoffEnd, error) {
	return r.pendingEnds, nil
}

func (r *stubWorkerRepo) CompletePendingHandoffEnd(_ context.Context, _ int64, _ string, _ *int64) (bool, error) {
	return true, nil
}

func (r *stubWorkerRepo) ListDuePendingInvitations(context.Context, time.Time) ([]workerports.PendingInvitation, error) {
	return nil, nil
}

func (r *stubWorkerRepo) ListExpiredAvailabilities(context.Context, time.Time) ([]workerports.ExpiredAvailability, error) {
	return nil, nil
}

func (r *stubWorkerRepo) PurgeOldRecords(context.Context, time.Time, time.Time, time.Time, int, []int64) (workerports.PurgeCounts, error) {
	return workerports.PurgeCounts{}, nil
}

func (r *stubWorkerRepo) ArchiveUnattachedAttachments(context.Context, time.Time, time.Time) (int64, error) {
	return 0, nil
}

func (r *stubWorkerRepo) CancelCompactionsOfEndedSessions(context.Context, time.Time) ([]int64, error) {
	return nil, nil
}

func (r *stubWorkerRepo) ClosePermissionWaitsOfEndedSessions(context.Context, time.Time) ([]int64, error) {
	return nil, nil
}

func (r *stubWorkerRepo) SweepPermissionRequests(context.Context, time.Time) ([]workerports.SweptPermissionRequest, error) {
	return nil, nil
}

func (r *stubWorkerRepo) LoadMarkedProjects(context.Context, int64) (*domain.ProjectIndex, error) {
	return nil, nil
}

func (r *stubWorkerRepo) LoadSessionProjectInput(context.Context, int64) (domain.SessionProjectInput, error) {
	return domain.SessionProjectInput{}, nil
}

func (r *stubWorkerRepo) LoadThreadZDR(context.Context, int64, ports.ThreadZDRScope) (*domain.ThreadZDR, error) {
	return nil, nil
}

func (r *stubWorkerRepo) ListClientZDROwners(context.Context) ([]int64, error) {
	return nil, nil
}

func (r *stubWorkerRepo) ListThreadZDRNotices(context.Context, []int64) ([]domain.ThreadZDRNotice, error) {
	return nil, nil
}

func (*stubWorkerRepo) FreeUnclaimedSeats(context.Context, time.Time, time.Time) (int, error) {
	return 0, nil
}
