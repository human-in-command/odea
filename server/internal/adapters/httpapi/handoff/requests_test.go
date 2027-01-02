package handoff

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	handoffapp "odea/server/internal/app/handoff"
	launchapp "odea/server/internal/app/launch"
	toolaccountsapp "odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	handoffports "odea/server/internal/ports/handoff"
	launchports "odea/server/internal/ports/launch"
	toolaccountsports "odea/server/internal/ports/toolaccounts"
)

type (
	sharedInstallationRepository interface {
		launchports.InstallationRepository
		toolaccountsports.InstallationRepository
	}
	sharedToolAccountRepository interface {
		launchports.ToolAccountRepository
		toolaccountsports.ToolAccountRepository
	}
	sharedQuotaArbitrationRepository interface {
		launchports.QuotaArbitrationRepository
		toolaccountsports.QuotaArbitrationRepository
	}
	sharedConnectorConfigRepository interface {
		launchports.ConnectorConfigRepository
		toolaccountsports.ConnectorConfigRepository
	}
	sharedActionRepository interface {
		launchports.ActionRepository
		toolaccountsports.ActionRepository
	}
	sharedLaunchRepository interface {
		launchports.LaunchRepository
		toolaccountsports.LaunchRepository
	}
)

type handoffHTTPStubOrchRepo struct {
	handoffports.HandoffCoreRepository
	handoffports.HandoffRelayRepository
	handoffports.HandoffInventoryRepository
	handoffports.HandoffLifecycleRepository
	handoffports.HandoffReturnRepository
	handoffports.HandoffContextRepository
	handoffports.HandoffReminderRepository
	sharedLaunchRepository
	sharedActionRepository
	sharedInstallationRepository
	toolaccountsports.InstallationAccountsRepository
	sharedToolAccountRepository
	sharedQuotaArbitrationRepository
	sharedConnectorConfigRepository
	handoffports.ConnectorTelemetryRepository
	toolaccountsports.LevelOverrideRepository
	toolaccountsports.OrchestrationLevelRepository
	launchports.AuthzRepository
	launchports.LaunchApprovalRepository
	handoffports.WarmHibernateHandoffRepository
	handoffports.DeliveryRepository
	ports.ProjectMarksRepository
	ports.ThreadZDRRepository
	handoff       domain.Handoff
	hasHandoff    bool
	createdAction domain.Action
	breadcrumbs   []string
	installations []domain.Installation
	accounts      []domain.ToolAccount
	quotas        []domain.QuotaWindow
	deliveryState *domain.DeliverySessionState
}

func (r *handoffHTTPStubOrchRepo) CreateHandoff(_ context.Context, h domain.Handoff) (domain.Handoff, error) {
	h.ID = 42
	r.handoff = h
	r.hasHandoff = true
	return h, nil
}

func (r *handoffHTTPStubOrchRepo) GetActiveHandoffBySession(_ context.Context, sessionID int64) (domain.Handoff, error) {
	if !r.hasHandoff || r.handoff.SessionID != sessionID {
		return domain.Handoff{}, domain.ErrNotFound
	}
	return r.handoff, nil
}

func (r *handoffHTTPStubOrchRepo) GetBlockingHandoffStateBySession(_ context.Context, sessionID int64) (domain.HandoffState, error) {
	if r.hasHandoff && r.handoff.SessionID == sessionID {
		switch r.handoff.State {
		case domain.HandoffStateNote, domain.HandoffStateLaunch, domain.HandoffStateHibernated, domain.HandoffStateDone:
			return domain.HandoffState(r.handoff.State), nil
		}
	}
	return "", nil
}

func (r *handoffHTTPStubOrchRepo) UpdateHandoffNoteAndLaunch(_ context.Context, _ int64, note string, actionID int64, depositedAt time.Time) (domain.Handoff, error) {
	r.handoff.State = domain.HandoffStateLaunch
	r.handoff.HandoffNote = note
	r.handoff.ActionID = &actionID
	r.handoff.DepositedAt = &depositedAt
	return r.handoff, nil
}

func (r *handoffHTTPStubOrchRepo) CreateAction(_ context.Context, a domain.Action) (domain.Action, error) {
	a.ID = 77
	r.createdAction = a
	return a, nil
}

func (r *handoffHTTPStubOrchRepo) GetActionByID(_ context.Context, actionID int64) (domain.Action, error) {
	if r.createdAction.ID == actionID {
		return r.createdAction, nil
	}
	return domain.Action{}, domain.ErrNotFound
}

func (r *handoffHTTPStubOrchRepo) FindInstallationByMachineAndTool(_ context.Context, _ int64, _ string) (domain.Installation, error) {
	return domain.Installation{}, domain.ErrNotFound
}

func (r *handoffHTTPStubOrchRepo) ListInstallationsByMachine(_ context.Context, _ int64) ([]domain.Installation, error) {
	return r.installations, nil
}

func (r *handoffHTTPStubOrchRepo) ListToolAccountsByOwner(_ context.Context, _ int64) ([]domain.ToolAccount, error) {
	return r.accounts, nil
}

func (r *handoffHTTPStubOrchRepo) ListQuotasByOwner(_ context.Context, _ int64) ([]domain.QuotaWindow, error) {
	return r.quotas, nil
}

func (r *handoffHTTPStubOrchRepo) ResolveHandoffOriginalContext(context.Context, int64) (string, string, error) {
	return "", "", nil
}

func (r *handoffHTTPStubOrchRepo) RecordHandoffNoteSignal(context.Context, int64, int64) error {
	return nil
}

func (r *handoffHTTPStubOrchRepo) GetUserAutoSuccessorConfig(context.Context, int64) (domain.UserAutoSuccessorConfig, error) {
	return domain.UserAutoSuccessorConfig{}, nil
}

func (r *handoffHTTPStubOrchRepo) GetHandoffReturnTimestamp(context.Context, int64) (*time.Time, error) {
	return nil, nil
}

func (r *handoffHTTPStubOrchRepo) ListHandoffReturnTimestamps(context.Context, []int64) (map[int64]time.Time, error) {
	return nil, nil
}

func (r *handoffHTTPStubOrchRepo) GetSuccessorRecentReturn(context.Context, int64) (domain.SuccessorRecentReturn, error) {
	return domain.SuccessorRecentReturn{}, nil
}

func (r *handoffHTTPStubOrchRepo) BuildSessionThreadInventory(context.Context, int64, int64, time.Time) ([]domain.HandoffThreadInventory, error) {
	return nil, nil
}

func (r *handoffHTTPStubOrchRepo) ListAliveSpawnedSessions(context.Context, int64) ([]domain.HandoffLaunchedSession, int, error) {
	return nil, 0, nil
}

func (r *handoffHTTPStubOrchRepo) TakesPartInTeamThread(context.Context, int64) (bool, error) {
	return false, nil
}

func (r *handoffHTTPStubOrchRepo) ListInventoryChoicesByMachine(context.Context, int64) ([]domain.InventoryChoice, error) {
	return nil, nil
}

func (r *handoffHTTPStubOrchRepo) ListInventoryChoicesByMachines(context.Context, []int64) (map[int64][]domain.InventoryChoice, error) {
	return nil, nil
}

func (r *handoffHTTPStubOrchRepo) ListOpenSessionsForArbitration(context.Context, int64) ([]domain.ArbitrationSession, error) {
	return nil, nil
}

func (r *handoffHTTPStubOrchRepo) CountOpenSessionsByAccount(context.Context, int64) (map[int64]int, error) {
	return map[int64]int{}, nil
}

func (r *handoffHTTPStubOrchRepo) GetUserAutoSwitchOnUnavailable(context.Context, int64) (bool, error) {
	return false, nil
}

func (r *handoffHTTPStubOrchRepo) ListProviderLastLaunches(context.Context, int64) ([]domain.ProviderLastLaunch, error) {
	return nil, nil
}

func (r *handoffHTTPStubOrchRepo) ListUserLevelOverrides(context.Context, int64) ([]domain.UserLevelOverride, error) {
	return nil, nil
}

func (r *handoffHTTPStubOrchRepo) ListUserLevelModelChoices(context.Context, int64) ([]domain.LevelModelChoice, error) {
	return nil, nil
}

func (r *handoffHTTPStubOrchRepo) ListInstallationAccountsByInstallationIDs(context.Context, []int64) (map[int64][]domain.InstallationAccount, error) {
	return nil, nil
}

func (r *handoffHTTPStubOrchRepo) RecordArbitrationDecision(context.Context, domain.ArbitrationAuditEntry) error {
	return nil
}

func (r *handoffHTTPStubOrchRepo) LoadMarkedProjects(context.Context, int64) (*domain.ProjectIndex, error) {
	return nil, nil
}

func (r *handoffHTTPStubOrchRepo) LoadSessionProjectInput(context.Context, int64) (domain.SessionProjectInput, error) {
	return domain.SessionProjectInput{}, nil
}

func (r *handoffHTTPStubOrchRepo) GetSessionHandoffMetadata(context.Context, int64) (string, string, *int64, error) {
	return "", "", nil, nil
}

func (r *handoffHTTPStubOrchRepo) GetSessionLastSpawnAction(context.Context, int64) (*domain.Action, error) {
	return nil, nil
}

func (r *handoffHTTPStubOrchRepo) IsLiaisonSession(context.Context, int64) (bool, error) {
	return false, nil
}

func (r *handoffHTTPStubOrchRepo) GetLaunchApproval(context.Context, int64, int64, *int64) (domain.LaunchApproval, error) {
	return domain.LaunchApproval{}, nil
}

func (r *handoffHTTPStubOrchRepo) ConsumeLaunchApproval(context.Context, int64, string, *int64, *int64, *int64, *int64, time.Time) (bool, error) {
	return true, nil
}

func (r *handoffHTTPStubOrchRepo) UpsertInstallationAccount(context.Context, domain.InstallationAccount) error {
	return nil
}

func (r *handoffHTTPStubOrchRepo) SyncInstallationAccounts(context.Context, int64, []domain.InstallationAccount) error {
	return nil
}

func (r *handoffHTTPStubOrchRepo) PostHandoffStageLines(context.Context, int64, string, []byte, time.Time) ([]domain.HandoffTransferredThread, error) {
	return nil, nil
}

func (r *handoffHTTPStubOrchRepo) LoadThreadZDR(context.Context, int64, ports.ThreadZDRScope) (*domain.ThreadZDR, error) {
	return nil, nil
}

func (r *handoffHTTPStubOrchRepo) InsertSessionBreadcrumb(_ context.Context, _ int64, _ *int64, _ string, line string, _ time.Time) (int64, error) {
	r.breadcrumbs = append(r.breadcrumbs, line)
	return int64(len(r.breadcrumbs)), nil
}

func (r *handoffHTTPStubOrchRepo) GetDeliverySessionState(_ context.Context, sessionID int64) (domain.DeliverySessionState, error) {
	if r.deliveryState != nil {
		return *r.deliveryState, nil
	}
	return domain.DeliverySessionState{SessionID: sessionID}, nil
}

func TestHandleRequestHandoffWithLevelAndDepositReminder(t *testing.T) {
	now := time.Date(2026, 12, 7, 19, 0, 0, 0, time.UTC)
	sessRepo := &stubSessionRepo{
		sess: domain.SessionDetail{
			Session: domain.Session{
				ID:      101,
				AgentID: 10,
				Code:    "abcde",
				Adapter: "claude",
				CWD:     "/repo",
			},
			AgentName:   "dev",
			AgentType:   "claude-code",
			Repo:        "agora",
			MachineID:   1,
			MachineName: "box",
			OwnerUserID: 7,
		},
	}
	u10 := 10.0
	orchRepo := &handoffHTTPStubOrchRepo{
		accounts: []domain.ToolAccount{
			{ID: 1, OwnerUserID: 7, Provider: "google", Label: "Google", Type: "subscription"},
		},
		quotas: []domain.QuotaWindow{
			{ToolAccountID: 1, Scope: "", WindowName: "5h", Utilization: &u10, MeasuredAt: now},
		},
		installations: []domain.Installation{
			{ID: 5, MachineID: 1, Tool: "gemini", Version: "1.0.0"},
		},
	}
	accounts := toolaccountsapp.NewService(stubTxManager{}, toolaccountsapp.Stores{
		Launches:         orchRepo,
		Actions:          orchRepo,
		Installations:    orchRepo,
		InstallAccounts:  orchRepo,
		ToolAccounts:     orchRepo,
		Quotas:           orchRepo,
		ConnectorConfig:  orchRepo,
		InventoryChoices: orchRepo,
		LevelOverrides:   orchRepo,
		Levels:           orchRepo,
		ProjectMarks:     orchRepo,
	}, nil, sessRepo, &recordingBus{}, stubClock{now: now})
	launches := launchapp.NewService(stubTxManager{}, launchapp.Stores{
		Launches:        orchRepo,
		Actions:         orchRepo,
		Installations:   orchRepo,
		ToolAccounts:    orchRepo,
		Quotas:          orchRepo,
		ConnectorConfig: orchRepo,
		Authz:           orchRepo,
		LaunchApprovals: orchRepo,
		ThreadZDR:       orchRepo,
		Handoffs:        orchRepo,
	}, accounts, nil, sessRepo, nil, &recordingBus{}, stubClock{now: now})
	handoffSvc := handoffapp.NewService(stubTxManager{}, handoffapp.Stores{
		HandoffCore:        orchRepo,
		HandoffRelay:       orchRepo,
		HandoffInventory:   orchRepo,
		Handoffs:           orchRepo,
		HandoffReturns:     orchRepo,
		HandoffContext:     orchRepo,
		HandoffReminders:   orchRepo,
		Launches:           orchRepo,
		Actions:            orchRepo,
		Installations:      orchRepo,
		ToolAccounts:       orchRepo,
		Quotas:             orchRepo,
		ConnectorConfig:    orchRepo,
		ConnectorTelemetry: orchRepo,
		Authz:              orchRepo,
		WarmHibernate:      orchRepo,
	}, sessRepo, nil, &recordingBus{}, stubClock{now: now}, launches)
	h := &handler{deps: Deps{Handoffs: handoffSvc, FindSessionPathID: numericSessionID}}

	// 1. POST /api/v3/sessions/101/handoffs with level="advanced"
	reqBody := bytes.NewBufferString(`{"level":"advanced"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v3/sessions/101/handoffs", reqBody)
	req.SetPathValue("session_id", "101")
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 7, UserLogin: "owner", PlatformAdmin: true}
	req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, actor))
	rec := httptest.NewRecorder()
	h.handleRequestHandoff(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("POST handoffs status = %d, want 201: %s", rec.Code, rec.Body.String())
	}
	var pMap map[string]any
	_ = json.Unmarshal(orchRepo.handoff.Parameters, &pMap)
	if lvl, _ := pMap["level"].(string); lvl != "advanced" {
		t.Fatalf("stored handoff level = %q, want advanced", lvl)
	}
	if tool, _ := pMap["tool"].(string); tool != "gemini" {
		t.Fatalf("arbitrated tool = %q, want gemini", tool)
	}

	// 2. POST /api/v3/sessions/101/handoff-note without continuity headings -> 200 OK.
	depBody := bytes.NewBufferString(`{"note":"## In progress\nStill working on tests."}`)
	depReq := httptest.NewRequest(http.MethodPost, "/api/v3/sessions/101/handoff-note", depBody)
	depReq.SetPathValue("session_id", "101")
	sessActor := domain.Actor{Kind: domain.ActorSession, UserID: 7, AgentID: 10, SessionID: 101, AgentName: "dev", MachineName: "box"}
	depReq = depReq.WithContext(context.WithValue(depReq.Context(), httpx.ActorContextKey{}, sessActor))
	depRec := httptest.NewRecorder()
	h.handleDepositHandoffNote(depRec, depReq)

	if depRec.Code != http.StatusOK {
		t.Fatalf("POST handoff-note status = %d, want 200 (must never block/422): %s", depRec.Code, depRec.Body.String())
	}
	var depResp map[string]any
	if err := json.Unmarshal(depRec.Body.Bytes(), &depResp); err != nil {
		t.Fatalf("decode deposit response: %v", err)
	}
	if _, exists := depResp["reminder"]; exists {
		t.Fatalf("unexpected post-mortem reminder in response: %+v", depResp)
	}
}

func TestHandleRequestHandoff_CreditPausedLaunchesImmediatelyWithoutNote(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	sessRepo := &stubSessionRepo{
		sess: domain.SessionDetail{
			Session: domain.Session{
				ID: 101, AgentID: 10, Code: "abcde", Adapter: "claude", CWD: "/repo",
			},
			AgentName: "dev", AgentType: "claude-code", Repo: "agora",
			MachineID: 1, MachineName: "box", OwnerUserID: 7,
		},
	}
	u10 := 10.0
	orchRepo := &handoffHTTPStubOrchRepo{
		accounts:      []domain.ToolAccount{{ID: 1, OwnerUserID: 7, Provider: "google", Label: "Google", Type: "subscription"}},
		quotas:        []domain.QuotaWindow{{ToolAccountID: 1, Scope: "", WindowName: "5h", Utilization: &u10, MeasuredAt: now}},
		installations: []domain.Installation{{ID: 5, MachineID: 1, Tool: "gemini", Version: "1.0.0"}},
		deliveryState: &domain.DeliverySessionState{SessionID: 101, CreditPaused: true},
	}
	accounts := toolaccountsapp.NewService(stubTxManager{}, toolaccountsapp.Stores{
		Launches:         orchRepo,
		Actions:          orchRepo,
		Installations:    orchRepo,
		InstallAccounts:  orchRepo,
		ToolAccounts:     orchRepo,
		Quotas:           orchRepo,
		ConnectorConfig:  orchRepo,
		InventoryChoices: orchRepo,
		LevelOverrides:   orchRepo,
		Levels:           orchRepo,
		ProjectMarks:     orchRepo,
	}, nil, sessRepo, &recordingBus{}, stubClock{now: now})
	launches := launchapp.NewService(stubTxManager{}, launchapp.Stores{
		Launches:        orchRepo,
		Actions:         orchRepo,
		Installations:   orchRepo,
		ToolAccounts:    orchRepo,
		Quotas:          orchRepo,
		ConnectorConfig: orchRepo,
		Authz:           orchRepo,
		LaunchApprovals: orchRepo,
		ThreadZDR:       orchRepo,
		Handoffs:        orchRepo,
	}, accounts, nil, sessRepo, nil, &recordingBus{}, stubClock{now: now})
	handoffSvc := handoffapp.NewService(stubTxManager{}, handoffapp.Stores{
		HandoffCore:        orchRepo,
		HandoffRelay:       orchRepo,
		HandoffInventory:   orchRepo,
		Handoffs:           orchRepo,
		HandoffReturns:     orchRepo,
		HandoffContext:     orchRepo,
		HandoffReminders:   orchRepo,
		Launches:           orchRepo,
		Actions:            orchRepo,
		Installations:      orchRepo,
		ToolAccounts:       orchRepo,
		Quotas:             orchRepo,
		ConnectorConfig:    orchRepo,
		ConnectorTelemetry: orchRepo,
		Authz:              orchRepo,
		WarmHibernate:      orchRepo,
		Delivery:           orchRepo,
	}, sessRepo, nil, &recordingBus{}, stubClock{now: now}, launches)
	hdl := &handler{deps: Deps{Handoffs: handoffSvc, FindSessionPathID: numericSessionID}}

	req := httptest.NewRequest(http.MethodPost, "/api/v3/ui/sessions/101/handoffs", bytes.NewBufferString(`{"tool":"gemini"}`))
	req.SetPathValue("session_id", "101")
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 7, UserLogin: "owner", PlatformAdmin: true}
	req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, actor))
	rec := httptest.NewRecorder()
	hdl.handleRequestHandoff(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", rec.Code, rec.Body.String())
	}
	var resp handoffRequestResponseJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.Handoff.State != domain.HandoffStateLaunch {
		t.Fatalf("state = %q, want launch", resp.Handoff.State)
	}
	if resp.Line != "paused on credit — successor launch queued immediately without a handoff note" {
		t.Fatalf("line = %q", resp.Line)
	}
	if len(orchRepo.breadcrumbs) != 0 {
		t.Fatalf("expected no handoff-note breadcrumbs, got %v", orchRepo.breadcrumbs)
	}
	if orchRepo.createdAction.ID == 0 {
		t.Fatal("expected immediate spawn action")
	}
}
