package handoff

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	launchapp "odea/server/internal/app/launch"
	runtimeapp "odea/server/internal/app/runtime"
	toolaccountsapp "odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	handoffports "odea/server/internal/ports/handoff"
	launchports "odea/server/internal/ports/launch"
	runtimeports "odea/server/internal/ports/runtime"
	toolaccountsports "odea/server/internal/ports/toolaccounts"
	"odea/shared/apiv3"
)

type (
	sharedActionRepository interface {
		launchports.ActionRepository
		toolaccountsports.ActionRepository
	}
	sharedConnectorConfigRepository interface {
		launchports.ConnectorConfigRepository
		toolaccountsports.ConnectorConfigRepository
	}
	sharedInstallationRepository interface {
		launchports.InstallationRepository
		toolaccountsports.InstallationRepository
	}
	sharedLaunchRepository interface {
		launchports.LaunchRepository
		toolaccountsports.LaunchRepository
	}
	sharedMachineLookup interface {
		launchports.MachineLookup
		toolaccountsports.MachineLookup
	}
	sharedQuotaArbitrationRepository interface {
		launchports.QuotaArbitrationRepository
		toolaccountsports.QuotaArbitrationRepository
	}
	sharedSessionStore interface {
		launchports.SessionStore
		toolaccountsports.SessionStore
	}
	sharedToolAccountRepository interface {
		launchports.ToolAccountRepository
		toolaccountsports.ToolAccountRepository
	}
)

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

type lot1aRepoPorts interface {
	sharedActionRepository
	launchports.AuthzRepository
	sharedConnectorConfigRepository
	launchports.HandoffNoteCancellationRepository
	toolaccountsports.InstallationAccountsRepository
	sharedInstallationRepository
	launchports.LaunchApprovalRepository
	sharedLaunchRepository
	toolaccountsports.LevelOverrideRepository
	toolaccountsports.OrchestrationLevelRepository
	sharedQuotaArbitrationRepository
	launchports.SpawnActionRepository
	sharedToolAccountRepository
	launchports.WarmHibernateCancellationRepository
	handoffports.HandoffContextRepository
	handoffports.HandoffCoreRepository
	handoffports.HandoffInventoryRepository
	handoffports.HandoffLifecycleRepository
	handoffports.HandoffRelayRepository
	handoffports.HandoffReminderRepository
	handoffports.HandoffReturnRepository
	handoffports.WarmHibernateHandoffRepository
	ports.ProjectMarksRepository
	ports.ThreadZDRRepository
	metricStores
}

type metricStores interface {
	runtimeports.ConnectorBatchRepository
	runtimeports.ConnectorTelemetryRepository
	runtimeports.CompactionLifecycleRepository
	runtimeports.InstallationRepository
}

type lot1aOrchRepo struct {
	lot1aRepoPorts
	memoryMachineAccess
	levelChoices []domain.LevelModelChoice

	installations []domain.Installation
	choices       []domain.InventoryChoice
	toolAccounts  []domain.ToolAccount
	quotas        []domain.QuotaWindow
	termStates    map[int64]domain.SessionTerminationState
	spawnActions  map[int64]domain.Action

	handoffs          map[int64]domain.Handoff
	recentReturns     map[int64]domain.SuccessorRecentReturn
	sessionMetricsMin map[int64]*int
	autoCfg           domain.UserAutoSuccessorConfig
	autoGuard         domain.AutoHandoffGuard

	createdActions []domain.Action
	nextActionID   int64
	nextHandoffID  int64
}

type testStores struct {
	Stores
	launches launchapp.Stores
	accounts toolaccountsapp.Stores
}

func lot1aStores(repo *lot1aOrchRepo) testStores {
	return testStores{
		Stores: Stores{
			HandoffInventory: repo, Handoffs: repo, HandoffReturns: repo, HandoffCore: repo, HandoffRelay: repo,
			HandoffContext: repo, HandoffReminders: repo, WarmHibernate: repo, Launches: repo, Actions: repo,
			Installations: repo, ConnectorConfig: repo, ToolAccounts: repo, Quotas: repo, ConnectorTelemetry: repo, Authz: repo,
		},
		launches: launchapp.Stores{
			ToolAccounts: repo, Quotas: repo, Installations: repo, Launches: repo, LaunchApprovals: repo, Actions: repo, SpawnActions: repo, Handoffs: repo, WarmHibernateCancel: repo, ConnectorConfig: repo, Authz: repo, ThreadZDR: repo,
		},
		accounts: toolaccountsapp.Stores{
			ToolAccounts: repo, Quotas: repo, Installations: repo, InstallAccounts: repo, MachineAccess: repo, Launches: repo, Actions: repo, ConnectorConfig: repo, LevelOverrides: repo, Levels: repo, ProjectMarks: repo,
		},
	}
}

type testMachines interface {
	sharedMachineLookup
	sharedMachineLookup
}

func newTestService(tx ports.TxManager, stores testStores, machines testMachines, sessions launchports.SessionStore, bus ports.EventBus, clk ports.Clock) *Service {
	accounts := toolaccountsapp.NewService(tx, stores.accounts, machines, sessions, bus, clk)
	launches := launchapp.NewService(tx, stores.launches, accounts, machines, sessions, nil, bus, clk)
	svc := NewService(tx, stores.Stores, sessions, nil, bus, clk, launches)
	launches.SetHandoffs(svc)
	return svc
}

func runtimeBeside(svc *Service, repo metricStores) *runtimeapp.Service {
	rtSvc := runtimeapp.NewService(svc.tx, runtimeapp.Stores{
		ConnectorBatch: repo, ConnectorTelemetry: repo, Compactions: repo, Installations: repo,
	}, svc.sessions, svc.messaging, svc.bus, svc.clock, svc, svc.launches)
	rtSvc.SetEphemeralStore(svc.ephemeral)
	return rtSvc
}

type lot1aMachineRepo struct {
	sharedMachineLookup
	machines map[string]domain.Machine
}

func (r *lot1aMachineRepo) GetMachineByOwnerAndName(_ context.Context, _ int64, name string) (domain.Machine, error) {
	if m, ok := r.machines[name]; ok {
		return m, nil
	}
	return domain.Machine{}, domain.ErrNotFound
}

type lot1aSessionRepo struct {
	sharedSessionStore
	sessions map[int64]domain.SessionDetail
}

func (r *lot1aSessionRepo) GetSessionByID(_ context.Context, id int64) (domain.SessionDetail, error) {
	if s, ok := r.sessions[id]; ok {
		return s, nil
	}
	return domain.SessionDetail{}, domain.ErrNotFound
}

func assertRefusal(t *testing.T, err error, wantStatus int, wantCode apiv3.RefusalCode) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected refusal %d/%s, got nil", wantStatus, wantCode)
	}
	var ref *domain.Refusal
	if !errors.As(err, &ref) {
		t.Fatalf("expected *domain.Refusal (%d/%s), got %T: %v", wantStatus, wantCode, err, err)
	}
	if ref.HTTPStatus() != wantStatus || ref.Code != wantCode {
		t.Fatalf("got refusal %d/%s (%s), want %d/%s", ref.HTTPStatus(), ref.Code, ref.Why, wantStatus, wantCode)
	}
}

func (r *lot1aOrchRepo) ListSessionMeasures(context.Context, []int64) ([]domain.SessionMeasure, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) ListInstallationsByMachine(_ context.Context, _ int64) ([]domain.Installation, error) {
	return r.installations, nil
}

func (r *lot1aOrchRepo) ListInventoryChoicesByMachine(_ context.Context, _ int64) ([]domain.InventoryChoice, error) {
	return r.choices, nil
}

func (r *lot1aOrchRepo) ListToolAccountsByOwner(_ context.Context, _ int64) ([]domain.ToolAccount, error) {
	return r.toolAccounts, nil
}

func (r *lot1aOrchRepo) ListQuotasByOwner(_ context.Context, _ int64) ([]domain.QuotaWindow, error) {
	return r.quotas, nil
}

func (r *lot1aOrchRepo) FindInstallationByMachineAndTool(_ context.Context, _ int64, tool string) (domain.Installation, error) {
	for _, inst := range r.installations {
		if inst.Tool == tool {
			return inst, nil
		}
	}
	return domain.Installation{}, domain.ErrNotFound
}

func (r *lot1aOrchRepo) CreateAction(_ context.Context, action domain.Action) (domain.Action, error) {
	r.nextActionID++
	if action.ID == 0 {
		action.ID = r.nextActionID
	}
	r.createdActions = append(r.createdActions, action)
	return action, nil
}

func (r *lot1aOrchRepo) FindSpawnActionForSession(_ context.Context, sessionID, _ int64, _ string) (domain.Action, error) {
	if act, ok := r.spawnActions[sessionID]; ok {
		return act, nil
	}
	return domain.Action{}, domain.ErrNotFound
}

func (r *lot1aOrchRepo) CreateHandoff(_ context.Context, h domain.Handoff) (domain.Handoff, error) {
	r.nextHandoffID++
	h.ID = r.nextHandoffID
	if r.handoffs == nil {
		r.handoffs = make(map[int64]domain.Handoff)
	}
	r.handoffs[h.SessionID] = h
	return h, nil
}

func (r *lot1aOrchRepo) InsertSessionBreadcrumb(_ context.Context, _ int64, _ *int64, _, _ string, _ time.Time) (int64, error) {
	return 1, nil
}

func (r *lot1aOrchRepo) GetActiveHandoffBySession(_ context.Context, sessionID int64) (domain.Handoff, error) {
	if h, ok := r.handoffs[sessionID]; ok {
		return h, nil
	}
	return domain.Handoff{}, domain.ErrNotFound
}

func (r *lot1aOrchRepo) UpdateHandoffNoteAndLaunch(_ context.Context, handoffID int64, note string, actionID int64, now time.Time) (domain.Handoff, error) {
	for sid, handoff := range r.handoffs {
		if handoff.ID == handoffID {
			handoff.State = domain.HandoffStateLaunch
			handoff.HandoffNote = note
			handoff.ActionID = &actionID
			handoff.DepositedAt = &now
			r.handoffs[sid] = handoff
			return handoff, nil
		}
	}
	return domain.Handoff{}, domain.ErrNotFound
}

func (r *lot1aOrchRepo) GetUserAutoSuccessorConfig(_ context.Context, _ int64) (domain.UserAutoSuccessorConfig, error) {
	return r.autoCfg, nil
}

func (r *lot1aOrchRepo) UpsertSessionMetrics(_ context.Context, rec domain.SessionMetricRecord) error {
	if cand := domain.SessionMetricFillCandidate(rec); cand != nil {
		if r.sessionMetricsMin == nil {
			r.sessionMetricsMin = make(map[int64]*int)
		}
		prev := r.sessionMetricsMin[rec.SessionID]
		if prev == nil || *cand < *prev {
			v := *cand
			r.sessionMetricsMin[rec.SessionID] = &v
		}
	}
	return nil
}

func (r *lot1aOrchRepo) GetSessionAutoHandoffGuard(_ context.Context, _ int64) (domain.AutoHandoffGuard, error) {
	return r.autoGuard, nil
}

func (r *lot1aOrchRepo) TakesPartInTeamThread(_ context.Context, _ int64) (bool, error) {
	return false, nil
}

func (r *lot1aOrchRepo) GetSessionTerminationState(_ context.Context, sessionID int64) (domain.SessionTerminationState, error) {
	if st, ok := r.termStates[sessionID]; ok {
		return st, nil
	}
	return domain.SessionTerminationState{}, domain.ErrNotFound
}

func (*lot1aOrchRepo) GetActionByID(context.Context, int64) (domain.Action, error) {
	return domain.Action{}, domain.ErrNotFound
}

func (r *lot1aOrchRepo) GetHandoffByID(_ context.Context, id int64) (domain.Handoff, error) {
	for _, h := range r.handoffs {
		if h.ID == id {
			return h, nil
		}
	}
	return domain.Handoff{}, domain.ErrNotFound
}

func (r *lot1aOrchRepo) GetConnectorSessionGuards(_ context.Context, sessionIDs []int64) (map[int64]runtimeports.ConnectorSessionGuard, error) {
	var machineID int64
	if len(r.installations) > 0 {
		machineID = r.installations[0].MachineID
	}
	out := make(map[int64]runtimeports.ConnectorSessionGuard, len(sessionIDs))
	for _, id := range sessionIDs {
		out[id] = runtimeports.ConnectorSessionGuard{SessionID: id, MachineID: machineID}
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

func (r *lot1aOrchRepo) CompleteOpenCompactionsForSession(context.Context, int64, int, int, time.Time) ([]int64, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) BuildSessionThreadInventory(context.Context, int64, int64, time.Time) ([]domain.HandoffThreadInventory, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) ListAliveSpawnedSessions(context.Context, int64) ([]domain.HandoffLaunchedSession, int, error) {
	return nil, 0, nil
}

func (r *lot1aOrchRepo) GetSessionLastSpawnAction(context.Context, int64) (*domain.Action, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) GetSessionHandoffMetadata(context.Context, int64) (string, string, *int64, error) {
	return "", "", nil, nil
}

func (r *lot1aOrchRepo) SilentlyCancelPendingHandoffNotes(context.Context, int64, domain.HandoffAbandonCause, string, time.Time) (int64, error) {
	return 0, nil
}

func (r *lot1aOrchRepo) SetHandoffEnd(context.Context, int64, string, *int64) error {
	return nil
}

func (r *lot1aOrchRepo) GetBlockingHandoffStateBySession(context.Context, int64) (domain.HandoffState, error) {
	return "", nil
}

func (r *lot1aOrchRepo) GetSuccessorRecentReturn(_ context.Context, sessionID int64) (domain.SuccessorRecentReturn, error) {
	ret := r.recentReturns[sessionID]
	if ret.MinContextUsed == nil && r.sessionMetricsMin != nil {
		ret.MinContextUsed = r.sessionMetricsMin[sessionID]
	}
	return ret, nil
}

func (r *lot1aOrchRepo) PostHandoffStageLines(context.Context, int64, string, []byte, time.Time) ([]domain.HandoffTransferredThread, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) ListUserLevelOverrides(context.Context, int64) ([]domain.UserLevelOverride, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) ListUserLevelModelChoices(context.Context, int64) ([]domain.LevelModelChoice, error) {
	return r.levelChoices, nil
}

func (r *lot1aOrchRepo) RecordArbitrationDecision(context.Context, domain.ArbitrationAuditEntry) error {
	return nil
}

func (r *lot1aOrchRepo) LoadMarkedProjects(context.Context, int64) (*domain.ProjectIndex, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) ListProviderLastLaunches(context.Context, int64) ([]domain.ProviderLastLaunch, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) ResolveHandoffOriginalContext(context.Context, int64) (string, string, error) {
	return "", "", nil
}

func (r *lot1aOrchRepo) RecordHandoffNoteSignal(context.Context, int64, int64) error {
	return nil
}

type memoryMachineAccess struct {
	rows map[[2]int64]domain.MachineAccountAccess
}

func (m *memoryMachineAccess) UpsertMachineAccountAccess(_ context.Context, access domain.MachineAccountAccess) error {
	if m.rows == nil {
		m.rows = map[[2]int64]domain.MachineAccountAccess{}
	}
	m.rows[[2]int64{access.MachineID, access.ToolAccountID}] = access
	return nil
}

func (m *memoryMachineAccess) FindMachineAccountAccess(_ context.Context, machineID, toolAccountID int64) (*domain.MachineAccountAccess, error) {
	access, ok := m.rows[[2]int64{machineID, toolAccountID}]
	if !ok {
		return nil, nil
	}
	return &access, nil
}

func pendingRetries(svc *Service) []string {
	var keys []string
	for _, key := range reflect.ValueOf(svc.launches).Elem().FieldByName("deferred").FieldByName("entries").MapKeys() {
		keys = append(keys, key.String())
	}
	return keys
}
