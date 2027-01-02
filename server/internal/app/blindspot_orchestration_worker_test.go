package app_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	handoffapp "odea/server/internal/app/handoff"
	launchapp "odea/server/internal/app/launch"
	"odea/server/internal/app/shared"
	toolaccountsapp "odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	handoffports "odea/server/internal/ports/handoff"
	launchports "odea/server/internal/ports/launch"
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

type stubSessionRepo struct {
	sharedSessionStore
	launchports.SessionMetadataStore
	sessions         map[int64]domain.SessionDetail
	updatedReasoning map[int64]string
}

func (r *stubSessionRepo) GetSessionByID(_ context.Context, id int64) (domain.SessionDetail, error) {
	s, ok := r.sessions[id]
	if !ok {
		return domain.SessionDetail{}, domain.ErrNotFound
	}
	return s, nil
}

func (r *stubSessionRepo) UpdateSessionReasoning(_ context.Context, sessionID int64, reasoning string, _ time.Time) error {
	if r.updatedReasoning == nil {
		r.updatedReasoning = make(map[int64]string)
	}
	r.updatedReasoning[sessionID] = reasoning
	return nil
}

type stubOrchRepo struct {
	sharedActionRepository
	launchports.SpawnActionRepository
	sharedLaunchRepository
	handoffports.HandoffCoreRepository
	handoffports.HandoffRelayRepository
	handoffports.HandoffInventoryRepository
	handoffports.HandoffLifecycleRepository
	handoffports.HandoffReturnRepository
	handoffports.HandoffContextRepository
	handoffports.WarmHibernateHandoffRepository
	launchports.WarmHibernateCancellationRepository
	launchports.AuthzRepository
	sharedToolAccountRepository
	sharedQuotaArbitrationRepository
	sharedInstallationRepository
	toolaccountsports.InstallationAccountsRepository
	sharedConnectorConfigRepository
	toolaccountsports.LevelOverrideRepository
	toolaccountsports.OrchestrationLevelRepository
	spawnActions map[int64]domain.Action
	handoffs     map[int64]domain.Handoff
	created      []domain.Action
	nextActionID int64
}

func (*stubOrchRepo) GetSessionLineage(context.Context, int64) ([]int64, error) {
	return nil, nil
}

func (*stubOrchRepo) GetSessionTerminationState(context.Context, int64) (domain.SessionTerminationState, error) {
	return domain.SessionTerminationState{}, domain.ErrNotFound
}

func (*stubOrchRepo) RemoveSessionFromOpenThreads(context.Context, int64) error {
	return nil
}

func (*stubOrchRepo) TakesPartInTeamThread(context.Context, int64) (bool, error) {
	return false, nil
}

func (*stubOrchRepo) HibernatedHandoffExists(context.Context, int64) (bool, error) {
	return false, nil
}

func (*stubOrchRepo) DepositedHandoffExists(context.Context, int64) (bool, error) {
	return false, nil
}

func (*stubOrchRepo) AbandonDepositedHandoff(context.Context, int64, domain.HandoffAbandonCause, string, time.Time) (bool, error) {
	return false, nil
}

func (*stubOrchRepo) SilentlyCancelPendingHandoffNotes(context.Context, int64, domain.HandoffAbandonCause, string, time.Time) (int64, error) {
	return 0, nil
}

func (*stubOrchRepo) ListHandoffsByOwner(context.Context, int64, bool, int) ([]domain.Handoff, error) {
	return nil, nil
}

func (*stubOrchRepo) InsertSessionBreadcrumb(context.Context, int64, *int64, string, string, time.Time) (int64, error) {
	return 1, nil
}

func (*stubOrchRepo) BuildSessionThreadInventory(context.Context, int64, int64, time.Time) ([]domain.HandoffThreadInventory, error) {
	return nil, nil
}

func (*stubOrchRepo) ListAliveSpawnedSessions(context.Context, int64) ([]domain.HandoffLaunchedSession, int, error) {
	return nil, 0, nil
}

func (*stubOrchRepo) GetSessionLastSpawnAction(context.Context, int64) (*domain.Action, error) {
	return nil, nil
}

func (*stubOrchRepo) GetSessionHandoffMetadata(context.Context, int64) (string, string, *int64, error) {
	return "", "", nil, nil
}

func (*stubOrchRepo) SetHandoffPendingEnd(context.Context, int64, time.Time) error {
	return nil
}

func (r *stubOrchRepo) GetBlockingHandoffStateBySession(_ context.Context, sessionID int64) (domain.HandoffState, error) {
	if h, ok := r.handoffs[sessionID]; ok {
		switch h.State {
		case domain.HandoffStateNote, domain.HandoffStateLaunch, domain.HandoffStateHibernated, domain.HandoffStateDone:
			return domain.HandoffState(h.State), nil
		}
	}
	return "", nil
}

func (*stubOrchRepo) PostHandoffStageLines(context.Context, int64, string, []byte, time.Time) ([]domain.HandoffTransferredThread, error) {
	return nil, nil
}

func (*stubOrchRepo) ResolveHandoffOriginalContext(context.Context, int64) (string, string, error) {
	return "", "", nil
}

func (*stubOrchRepo) ListInventoryChoicesByMachine(context.Context, int64) ([]domain.InventoryChoice, error) {
	return nil, nil
}

func (*stubOrchRepo) ListInventoryChoicesByMachines(context.Context, []int64) (map[int64][]domain.InventoryChoice, error) {
	return nil, nil
}

func (*stubOrchRepo) ListInstallationsByMachine(context.Context, int64) ([]domain.Installation, error) {
	return nil, nil
}

func (*stubOrchRepo) ListInstallationAccountsByInstallationIDs(context.Context, []int64) (map[int64][]domain.InstallationAccount, error) {
	return nil, nil
}

func (*stubOrchRepo) ListUserLevelOverrides(context.Context, int64) ([]domain.UserLevelOverride, error) {
	return nil, nil
}

func (*stubOrchRepo) ListUserLevelModelChoices(context.Context, int64) ([]domain.LevelModelChoice, error) {
	return nil, nil
}

func (*stubOrchRepo) GetHandoffReturnTimestamp(context.Context, int64) (*time.Time, error) {
	return nil, nil
}

func (*stubOrchRepo) ListHandoffReturnTimestamps(context.Context, []int64) (map[int64]time.Time, error) {
	return nil, nil
}

func (*stubOrchRepo) GetSuccessorRecentReturn(context.Context, int64) (domain.SuccessorRecentReturn, error) {
	return domain.SuccessorRecentReturn{}, nil
}

func newWorkerStubOrchService(
	orchRepo *stubOrchRepo,
	sessRepo *stubSessionRepo,
	bus ports.EventBus,
	clk ports.Clock,
) *launchapp.Service {
	return launchapp.NewService(stubTxManager{}, launchapp.Stores{
		Actions:             orchRepo,
		SpawnActions:        orchRepo,
		Launches:            orchRepo,
		Handoffs:            orchRepo,
		WarmHibernateCancel: orchRepo,
		Authz:               orchRepo,
		ToolAccounts:        orchRepo,
		Quotas:              orchRepo,
		Installations:       orchRepo,
		ConnectorConfig:     orchRepo,
		SessionMetadata:     sessRepo,
	}, toolaccountsapp.NewService(stubTxManager{}, toolaccountsapp.Stores{
		Actions:          orchRepo,
		Launches:         orchRepo,
		ToolAccounts:     orchRepo,
		Quotas:           orchRepo,
		Installations:    orchRepo,
		InstallAccounts:  orchRepo,
		ConnectorConfig:  orchRepo,
		InventoryChoices: orchRepo,
		LevelOverrides:   orchRepo,
		Levels:           orchRepo,
	}, nil, sessRepo, bus, clk), nil, sessRepo, nil, bus, clk)
}

func newWorkerStubHandoffService(
	orchRepo *stubOrchRepo,
	sessRepo *stubSessionRepo,
	bus ports.EventBus,
	clk ports.Clock,
) *handoffapp.Service {
	return handoffapp.NewService(stubTxManager{}, handoffapp.Stores{
		Actions:          orchRepo,
		Launches:         orchRepo,
		HandoffCore:      orchRepo,
		HandoffRelay:     orchRepo,
		HandoffInventory: orchRepo,
		Handoffs:         orchRepo,
		HandoffReturns:   orchRepo,
		HandoffContext:   orchRepo,
		WarmHibernate:    orchRepo,
		Authz:            orchRepo,
		ToolAccounts:     orchRepo,
		Quotas:           orchRepo,
		Installations:    orchRepo,
		ConnectorConfig:  orchRepo,
	}, sessRepo, nil, bus, clk, newWorkerStubOrchService(orchRepo, sessRepo, bus, clk))
}

func (r *stubOrchRepo) GetActionByID(_ context.Context, actionID int64) (domain.Action, error) {
	for _, act := range r.created {
		if act.ID == actionID {
			return act, nil
		}
	}
	if act, ok := r.spawnActions[actionID]; ok {
		return act, nil
	}
	return domain.Action{}, domain.ErrNotFound
}

// No account is suspended in these scenarios (#121 reads the owner's accounts).
func (r *stubOrchRepo) ListQuotasByOwner(_ context.Context, _ int64) ([]domain.QuotaWindow, error) {
	return nil, nil
}

func (r *stubOrchRepo) ListToolAccountsByOwner(_ context.Context, _ int64) ([]domain.ToolAccount, error) {
	return nil, nil
}

func (r *stubOrchRepo) FindInstallationByMachineAndTool(_ context.Context, _ int64, _ string) (domain.Installation, error) {
	return domain.Installation{}, domain.ErrNotFound
}

func (r *stubOrchRepo) FindSpawnActionForSession(_ context.Context, sessionID, _ int64, _ string) (domain.Action, error) {
	if act, ok := r.spawnActions[sessionID]; ok {
		return act, nil
	}
	return domain.Action{}, domain.ErrNotFound
}

func (r *stubOrchRepo) CreateAction(_ context.Context, a domain.Action) (domain.Action, error) {
	r.nextActionID++
	if a.ID == 0 {
		a.ID = r.nextActionID
	}
	r.created = append(r.created, a)
	return a, nil
}

func (r *stubOrchRepo) GetActiveHandoffBySession(_ context.Context, sessionID int64) (domain.Handoff, error) {
	if h, ok := r.handoffs[sessionID]; ok {
		return h, nil
	}
	return domain.Handoff{}, domain.ErrNotFound
}

func (r *stubOrchRepo) UpdateHandoffNoteAndLaunch(_ context.Context, handoffID int64, note string, actionID int64, now time.Time) (domain.Handoff, error) {
	for sid, h := range r.handoffs {
		if h.ID == handoffID {
			h.State = domain.HandoffStateLaunch
			h.HandoffNote = note
			h.ActionID = &actionID
			h.DepositedAt = &now
			r.handoffs[sid] = h
			return h, nil
		}
	}
	return domain.Handoff{}, domain.ErrNotFound
}

func TestBuildTerminateActionParams_SpawnedAndOutsideLaunch(t *testing.T) {
	pid := 4242

	t.Run("spawned with top-level job", func(t *testing.T) {
		spawn := domain.Action{
			ID:     77,
			Result: json.RawMessage(`{"job":"bg-abc123","session_key":"sk-from-spawn"}`),
		}
		got, err := shared.BuildTerminateActionParams(shared.TerminatePayloadInput{
			MachineID: 3,
			SessionID: 10,
			Tool:      "claude-code",
			Code:      "c10",
			PID:       &pid,
			CWD:       "/srv/repo",
			Reason:    "done",
			EndReason: apiv3.SessionEndStopRequested,
			SpawnAct:  &spawn,
		})
		if err != nil {
			t.Fatalf("buildTerminateActionParams: %v", err)
		}
		if got.Mode != "launch" {
			t.Fatalf("expected mode=launch, got %v", got.Mode)
		}
		if got.EndReason != string(apiv3.SessionEndStopRequested) {
			t.Fatalf("expected end_reason=stop_requested, got %v", got.EndReason)
		}
		if got.Launch != 77 {
			t.Fatalf("expected launch=77, got %v", got.Launch)
		}
		if got.Job == nil || *got.Job != "bg-abc123" {
			t.Fatalf("expected job=bg-abc123, got %v", got.Job)
		}
		if got.SessionKey == nil || *got.SessionKey != "sk-from-spawn" {
			t.Fatalf("expected fallback session_key, got %v", got.SessionKey)
		}
		if got.Via != "" {
			t.Fatalf("did not expect via in launch mode: %v", got)
		}
	})

	t.Run("spawned with nested data.job", func(t *testing.T) {
		spawn := domain.Action{
			ID:     88,
			Result: json.RawMessage(`{"status":"done","data":{"job":"job-nested-9"}}`),
		}
		got, err := shared.BuildTerminateActionParams(shared.TerminatePayloadInput{
			MachineID:  3,
			SessionID:  11,
			Tool:       "claude-code",
			SessionKey: "sk-11",
			EndReason:  apiv3.SessionEndHandoff,
			SpawnAct:   &spawn,
		})
		if err != nil {
			t.Fatalf("buildTerminateActionParams: %v", err)
		}
		if got.Mode != "launch" || got.Job == nil || *got.Job != "job-nested-9" || got.Launch != 88 {
			t.Fatalf("unexpected launch params for nested data.job: %v", got)
		}
	})

	t.Run("outside launch via session key", func(t *testing.T) {
		got, err := shared.BuildTerminateActionParams(shared.TerminatePayloadInput{
			MachineID:  3,
			SessionID:  12,
			Tool:       "claude-code",
			SessionKey: "sk-manual-12",
			Code:       "m12",
			PID:        &pid,
			CWD:        "/home/dev/project",
			Reason:     "operator stop",
			EndReason:  apiv3.SessionEndStopRequested,
		})
		if err != nil {
			t.Fatalf("buildTerminateActionParams: %v", err)
		}
		if got.Mode != "outside_launch" {
			t.Fatalf("expected mode=outside_launch, got %v", got.Mode)
		}
		if got.Via != "key" {
			t.Fatalf("expected via=key, got %v", got.Via)
		}
		if got.PID != pid || got.CWD != "/home/dev/project" || got.Code != "m12" {
			t.Fatalf("missing outside_launch metadata: %v", got)
		}
	})

	t.Run("outside launch via pid when session key empty", func(t *testing.T) {
		got, err := shared.BuildTerminateActionParams(shared.TerminatePayloadInput{
			MachineID: 3,
			SessionID: 13,
			Tool:      "claude-code",
			Code:      "m13",
			PID:       &pid,
			CWD:       "/home/dev/project",
			EndReason: apiv3.SessionEndStopRequested,
		})
		if err != nil {
			t.Fatalf("buildTerminateActionParams: %v", err)
		}
		if got.Mode != "outside_launch" || got.Via != "pid" || got.PID != pid {
			t.Fatalf("expected outside_launch via pid, got %v", got)
		}
	})

	t.Run("rejects missing or legacy end_reason", func(t *testing.T) {
		for _, bad := range []apiv3.SessionEndReason{"", apiv3.SessionEndDetached, apiv3.SessionEndRestarted, "banana"} {
			if _, err := shared.BuildTerminateActionParams(shared.TerminatePayloadInput{
				MachineID: 3,
				SessionID: 14,
				Tool:      "claude-code",
				EndReason: bad,
			}); err == nil {
				t.Fatalf("shared.BuildTerminateActionParams(%q) succeeded, expected error", bad)
			}
		}
	})
}

func TestTerminateSession_OutsideLaunchAndSpawnedParity(t *testing.T) {
	ctx := context.Background()
	clk := &stubClock{now: time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)}
	bus := &recordingEventBus{}
	pid := 9001

	sessRepo := &stubSessionRepo{
		sessions: map[int64]domain.SessionDetail{
			101: {
				Session: domain.Session{
					ID:         101,
					Code:       "s101",
					SessionKey: "sk-manual-101",
					Adapter:    "claude-code",
					PID:        &pid,
					CWD:        "/workspace/manual",
				},
				AgentName:   "dev-agent",
				AgentType:   "claude-code",
				MachineID:   5,
				MachineName: "workstation",
				OwnerUserID: 1,
			},
		},
	}
	orchRepo := &stubOrchRepo{spawnActions: map[int64]domain.Action{}}
	svc := newWorkerStubOrchService(orchRepo, sessRepo, bus, clk)

	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "operator"}
	act, err := svc.TerminateSession(ctx, actor, 101, "manual cleanup")
	if err != nil {
		t.Fatalf("TerminateSession: %v", err)
	}
	var params map[string]any
	if err := json.Unmarshal(act.Parameters, &params); err != nil {
		t.Fatalf("unmarshal params: %v", err)
	}
	if params["mode"] != "outside_launch" || params["via"] != "key" {
		t.Fatalf("expected outside_launch via key, got %v", params)
	}
	if params["cwd"] != "/workspace/manual" || params["code"] != "s101" || params["pid"] != float64(pid) {
		t.Fatalf("expected cwd/code/pid in outside_launch params, got %v", params)
	}
}

func TestDepositHandoffNote_HonorsHandoffParameters(t *testing.T) {
	ctx := context.Background()
	clk := &stubClock{now: time.Date(2026, 12, 3, 10, 5, 0, 0, time.UTC)}
	bus := &recordingEventBus{}

	sessRepo := &stubSessionRepo{
		sessions: map[int64]domain.SessionDetail{
			201: {
				Session: domain.Session{
					ID:      201,
					AgentID: 11,
					Role:    "reviewer",
					Adapter: "claude-code",
					CWD:     "/workspace/app",
				},
				AgentName:   "claude-reviewer",
				AgentType:   "claude-code",
				Repo:        "org/app",
				MachineID:   7,
				MachineName: "build-host",
				OwnerUserID: 1,
			},
		},
	}
	handoffParams, _ := json.Marshal(map[string]any{
		"tool":      "codex",
		"model":     "gpt-5.3-codex",
		"reasoning": "xhigh",
		"thread_id": 55,
	})
	orchRepo := &stubOrchRepo{
		handoffs: map[int64]domain.Handoff{
			201: {
				ID:         9,
				SessionID:  201,
				AgentID:    11,
				State:      domain.HandoffStateNote,
				Parameters: handoffParams,
			},
		},
	}
	svc := newWorkerStubHandoffService(orchRepo, sessRepo, bus, clk)

	actor := domain.Actor{Kind: domain.ActorSession, UserID: 1, SessionID: 201, AgentID: 11, AgentName: "claude-reviewer", MachineName: "build-host"}
	_, launchAct, err := svc.DepositHandoffNote(ctx, actor, 201, "Continue the review from module B.")
	if err != nil {
		t.Fatalf("DepositHandoffNote: %v", err)
	}
	var params map[string]any
	if err := json.Unmarshal(launchAct.Parameters, &params); err != nil {
		t.Fatalf("unmarshal launch params: %v", err)
	}
	if params["tool"] != "codex" {
		t.Fatalf("expected handoff tool=codex, got %v", params["tool"])
	}
	if params["model"] != "gpt-5.3-codex" {
		t.Fatalf("expected handoff model=gpt-5.3-codex, got %v", params["model"])
	}
	if params["reasoning"] != "xhigh" {
		t.Fatalf("expected handoff reasoning=xhigh, got %v", params["reasoning"])
	}
	if params["thread_id"] != float64(55) {
		t.Fatalf("expected handoff thread_id=55, got %v", params["thread_id"])
	}
	if launchAct.OriginThreadID == nil || *launchAct.OriginThreadID != 55 {
		t.Fatalf("expected launch OriginThreadID=55, got %v", launchAct.OriginThreadID)
	}
	if params["name"] != "reviewer" {
		t.Fatalf("expected name=reviewer preserved, got %v", params["name"])
	}
}
