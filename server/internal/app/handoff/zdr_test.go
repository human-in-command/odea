package handoff

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	launchapp "odea/server/internal/app/launch"
	runtimeapp "odea/server/internal/app/runtime"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestZDRLaunchHandoffDepositMetricsAndFailover(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)
	clk := &stubClock{now: now}
	bus := &recordingEventBus{}

	repoCaps := []byte(`{"repositories":[
		{"name":"private-app","path":"/home/dev/private-app"},
		{"name":"public-oss","path":"/home/dev/public-oss"}
	]}`)

	baseRepo := &lot1aOrchRepo{
		installations: []domain.Installation{
			{ID: 1, MachineID: 10, MachineName: "devbox", Tool: "codex", Capabilities: repoCaps},
			{ID: 2, MachineID: 10, MachineName: "devbox", Tool: "claude-code", Capabilities: repoCaps},
		},
		choices: []domain.InventoryChoice{
			{MachineID: 10, Kind: "repository", Key: "/home/dev/private-app", State: "confirmed"},
			{MachineID: 10, Kind: "repository", Key: "/home/dev/public-oss", State: "confirmed"},
		},
		toolAccounts: []domain.ToolAccount{
			{ID: 1, OwnerUserID: 1, Provider: "anthropic", ZDR: domain.ZDRMarkYes},
		},
		autoCfg: domain.UserAutoSuccessorConfig{Enabled: true, Threshold: 100000},
		autoGuard: domain.AutoHandoffGuard{
			LaunchedByAgora: true,
		},
	}
	orchRepo := &markedOrchRepo{
		lot1aOrchRepo: baseRepo,
		projects: []domain.ProjectIndexRepo{
			{ID: 1, CanonicalKey: "private-app", DisplayName: "private-app", ClientZDR: true},
			{ID: 2, CanonicalKey: "public-oss", DisplayName: "public-oss", ClientZDR: false},
		},
		sessionCWDs: map[int64]string{
			301: "/home/dev/private-app",
			302: "/home/dev/public-oss",
		},
	}
	machRepo := &lot1aMachineRepo{
		machines: map[string]domain.Machine{
			"devbox": {ID: 10, OwnerUserID: 1, Name: "devbox"},
		},
	}
	sessRepo := &lot1aSessionRepo{
		sessions: map[int64]domain.SessionDetail{
			301: {
				Session: domain.Session{
					ID:         301,
					AgentID:    11,
					Code:       "s301x",
					Adapter:    "codex",
					CWD:        "/home/dev/private-app",
					LastSeenAt: now,
				},
				AgentName:   "codex-priv",
				AgentType:   "codex",
				Repo:        "private-app",
				MachineID:   10,
				MachineName: "devbox",
				OwnerUserID: 1,
			},
			302: {
				Session: domain.Session{
					ID:         302,
					AgentID:    12,
					Code:       "s302x",
					Adapter:    "codex",
					CWD:        "/home/dev/public-oss",
					LastSeenAt: now,
				},
				AgentName:   "codex-pub",
				AgentType:   "codex",
				Repo:        "public-oss",
				MachineID:   10,
				MachineName: "devbox",
				OwnerUserID: 1,
			},
		},
	}

	stores := lot1aStores(orchRepo.lot1aOrchRepo)
	stores.accounts.ProjectMarks = orchRepo
	svc := newTestService(stubTxManager{}, stores, machRepo, sessRepo, bus, clk)
	op := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "owner"}

	// 1a. LaunchSession: codex (unmarked) on private-app (client_zdr=true) refused 409 client_zdr_required.
	_, err := svc.launches.LaunchSession(ctx, op, launchapp.LaunchSessionInput{
		Machine: "devbox",
		Tool:    "codex",
		Repo:    "private-app",
		Role:    "worker",
	})
	assertRefusal(t, err, 409, domain.CodeClientZDRRequired)

	// 1a. LaunchSession: codex on public-oss (client_zdr=false) allowed.
	res, err := svc.launches.LaunchSession(ctx, op, launchapp.LaunchSessionInput{
		Machine: "devbox",
		Tool:    "codex",
		Repo:    "public-oss",
		Role:    "worker",
	})
	if err != nil || res.ChosenTool != "codex" {
		t.Fatalf("LaunchSession codex on public-oss: res=%+v err=%v", res, err)
	}

	// 1a. LaunchSession: claude-code (ZDR-marked) on private-app allowed.
	res, err = svc.launches.LaunchSession(ctx, op, launchapp.LaunchSessionInput{
		Machine: "devbox",
		Tool:    "claude-code",
		Repo:    "private-app",
		Role:    "worker",
	})
	if err != nil || res.ChosenTool != "claude-code" {
		t.Fatalf("LaunchSession claude-code on private-app: res=%+v err=%v", res, err)
	}

	// 1b. ArbitrateForRank: when ClientZDR is true, picks ZDR-marked claude-code, never unmarked codex.
	choice, err := svc.launches.ToolAccounts().ArbitrateForRank(ctx, 1, domain.StandardRank, baseRepo.installations, domain.ProjectMarks{ClientZDR: true}, "spawn", nil)
	if err != nil || choice == nil || choice.Model.Account != "anthropic" {
		t.Fatalf("ArbitrateForRank(ClientZDR=true) = (%+v, %v), want anthropic ZDR model", choice, err)
	}

	// 1c. RequestHandoff: non-ZDR session on private-app refused 409 client_zdr_required.
	_, err = svc.RequestHandoff(ctx, op, 301, RequestHandoffInput{Reason: "context full"})
	assertRefusal(t, err, 409, domain.CodeClientZDRRequired)

	// A level with an explicit model is refused before anything else (#125).
	_, err = svc.RequestHandoff(ctx, op, 301, RequestHandoffInput{Model: "claude-sonnet-5-5", Level: "advanced", Reason: "relay"})
	assertRefusal(t, err, 422, apiv3.CodeInvalidField)

	// 1c. RequestHandoff: overriding to claude-code on private-app allowed.
	if _, err := svc.RequestHandoff(ctx, op, 301, RequestHandoffInput{Tool: "claude-code", Reason: "switch to ZDR"}); err != nil {
		t.Fatalf("RequestHandoff to claude-code failed: %v", err)
	}

	// 1d. DepositHandoffNote: create handoff for public-oss codex, then enable ClientZDR -> deposit fails 409 client_zdr_required.
	if _, err := svc.RequestHandoff(ctx, op, 302, RequestHandoffInput{Tool: "codex", Reason: "handoff"}); err != nil {
		t.Fatalf("RequestHandoff codex on public-oss failed: %v", err)
	}
	orchRepo.projects[1].ClientZDR = true
	_, _, err = svc.DepositHandoffNote(ctx, op, 302, "continue work")
	assertRefusal(t, err, 409, domain.CodeClientZDRRequired)
	orchRepo.projects[1].ClientZDR = false

	// The owner's approval of the project is read for launches and handoffs, with any tool.
	baseRepo.choices = []domain.InventoryChoice{
		{MachineID: 10, Kind: "repository", Key: "/home/dev/private-app", State: "confirmed"},
		{MachineID: 10, Kind: "repository", Key: "/home/dev/public-oss", State: "excluded"},
	}
	for _, tool := range []string{"codex", "claude-code"} {
		_, err = svc.launches.LaunchSession(ctx, op, launchapp.LaunchSessionInput{Machine: "devbox", Tool: tool, Repo: "public-oss", Role: "worker"})
		assertRefusal(t, err, 409, apiv3.CodeRepositoryNeedsApproval)
	}
	_, _, err = svc.DepositHandoffNote(ctx, op, 302, "continue work")
	assertRefusal(t, err, 409, apiv3.CodeRepositoryNeedsApproval)
	_, err = svc.RequestHandoff(ctx, op, 302, RequestHandoffInput{Tool: "codex", Reason: "handoff"})
	assertRefusal(t, err, 409, apiv3.CodeRepositoryNeedsApproval)

	// Approved again -> DepositHandoffNote succeeds.
	baseRepo.choices = []domain.InventoryChoice{
		{MachineID: 10, Kind: "repository", Key: "/home/dev/private-app", State: "confirmed"},
		{MachineID: 10, Kind: "repository", Key: "/home/dev/public-oss", State: "confirmed"},
	}
	if _, _, err := svc.DepositHandoffNote(ctx, op, 302, "continue work"); err != nil {
		t.Fatalf("DepositHandoffNote after approval failed: %v", err)
	}

	// 1e. PutConnectorSessionMetrics: when only non-ZDR tool is installed on a ClientZDR repo,
	// auto-handoff is suppressed while the metric is still recorded.
	delete(baseRepo.handoffs, 301)
	baseRepo.installations = []domain.Installation{
		{ID: 1, MachineID: 10, MachineName: "devbox", Tool: "codex", Capabilities: repoCaps},
	}
	machActor := domain.Actor{Kind: domain.ActorMachine, UserID: 1, MachineID: 10, MachineName: "devbox"}
	highCtx := 150000
	inTurnFalse := false
	acks, err := runtimeBeside(svc, baseRepo).PutConnectorSessionMetrics(ctx, machActor, []runtimeapp.ConnectorSessionMetricInput{
		{SessionID: 301, Tool: "codex", ContextUsed: &highCtx, InTurn: &inTurnFalse, Nature: "fill", MetricState: "ok"},
	})
	if err != nil {
		t.Fatalf("PutConnectorSessionMetrics: %v", err)
	}
	if len(acks) != 1 || !acks[0].Taken || acks[0].AutoHandoffTriggered {
		t.Fatalf("expected metric taken without auto-handoff on ZDR-blocked session, got %+v", acks)
	}
}

// zdrUnreadableChoicesRepo overrides the inventory choices read with a failure.
type zdrUnreadableChoicesRepo struct {
	*lot1aOrchRepo
}

func (r *zdrUnreadableChoicesRepo) ListInventoryChoicesByMachine(_ context.Context, _ int64) ([]domain.InventoryChoice, error) {
	return nil, errors.New("inventory choices unreadable")
}

// A guard read that fails refuses the launch and the relay.
func TestZDRGuardReadFailureRefuses(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)
	clk := &stubClock{now: now}
	bus := &recordingEventBus{}

	repoCaps := []byte(`{"repositories":[
		{"name":"private-app","path":"/home/dev/private-app"},
		{"name":"public-oss","path":"/home/dev/public-oss"}
	]}`)

	repo := &zdrUnreadableChoicesRepo{lot1aOrchRepo: &lot1aOrchRepo{
		installations: []domain.Installation{
			{ID: 1, MachineID: 10, MachineName: "devbox", Tool: "codex", Capabilities: repoCaps},
			{ID: 2, MachineID: 10, MachineName: "devbox", Tool: "claude-code", Capabilities: repoCaps},
		},
		choices: []domain.InventoryChoice{
			{MachineID: 10, Kind: "repository", Key: "/home/dev/private-app", State: "confirmed"},
			{MachineID: 10, Kind: "repository", Key: "/home/dev/public-oss", State: "confirmed"},
		},
		autoCfg:   domain.UserAutoSuccessorConfig{Enabled: true, Threshold: 100000},
		autoGuard: domain.AutoHandoffGuard{LaunchedByAgora: true},
	}}
	machRepo := &lot1aMachineRepo{
		machines: map[string]domain.Machine{
			"devbox": {ID: 10, OwnerUserID: 1, Name: "devbox"},
		},
	}
	sessRepo := &lot1aSessionRepo{
		sessions: map[int64]domain.SessionDetail{
			301: {
				Session: domain.Session{
					ID: 301, AgentID: 11, Code: "s301x", Adapter: "codex",
					CWD: "/home/dev/private-app", LastSeenAt: now,
				},
				AgentName: "codex-priv", AgentType: "codex",
				Repo: "private-app", MachineID: 10, MachineName: "devbox", OwnerUserID: 1,
			},
			302: {
				Session: domain.Session{
					ID: 302, AgentID: 12, Code: "s302x", Adapter: "codex",
					CWD: "/home/dev/public-oss", LastSeenAt: now,
				},
				AgentName: "codex-pub", AgentType: "codex",
				Repo: "public-oss", MachineID: 10, MachineName: "devbox", OwnerUserID: 1,
			},
		},
	}

	stores := lot1aStores(repo.lot1aOrchRepo)
	stores.ConnectorConfig, stores.launches.ConnectorConfig = repo, repo
	stores.accounts.ConnectorConfig = repo
	svc := newTestService(stubTxManager{}, stores, machRepo, sessRepo, bus, clk)
	op := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "owner"}

	// LaunchSession refuses with a plain error and creates nothing.
	_, err := svc.launches.LaunchSession(ctx, op, launchapp.LaunchSessionInput{
		Machine: "devbox",
		Tool:    "codex",
		Repo:    "public-oss",
		Role:    "worker",
	})
	if err == nil {
		t.Fatalf("expected a refused launch when inventory choices are unreadable")
	}
	if !errors.Is(err, domain.ErrUnavailable) {
		t.Fatalf("expected a temporary 503, got %v", err)
	}
	if len(repo.createdActions) != 0 {
		t.Fatalf("a refused launch created actions: %+v", repo.createdActions)
	}

	// RequestHandoff refuses before creating the handoff record.
	_, err = svc.RequestHandoff(ctx, op, 301, RequestHandoffInput{Tool: "codex", Reason: "context full"})
	if err == nil {
		t.Fatalf("expected a refused handoff when inventory choices are unreadable")
	}
	if !errors.Is(err, domain.ErrUnavailable) {
		t.Fatalf("expected a temporary 503, got %v", err)
	}
	if len(repo.handoffs) != 0 {
		t.Fatalf("a refused handoff created handoff records: %+v", repo.handoffs)
	}

	// DepositHandoffNote refuses on an existing note-state handoff and leaves it in place.
	handoffParams, _ := json.Marshal(map[string]any{"tool": "codex"})
	repo.handoffs = map[int64]domain.Handoff{
		302: {ID: 7, SessionID: 302, State: domain.HandoffStateNote, Parameters: handoffParams, TriggerKind: "manual"},
	}
	_, _, err = svc.DepositHandoffNote(ctx, op, 302, "continue work")
	if err == nil {
		t.Fatalf("expected a refused deposit when inventory choices are unreadable")
	}
	if !errors.Is(err, domain.ErrUnavailable) {
		t.Fatalf("expected a temporary 503, got %v", err)
	}
	if repo.handoffs[302].State != domain.HandoffStateNote || repo.handoffs[302].ActionID != nil {
		t.Fatalf("a refused deposit still launched the handoff: %+v", repo.handoffs[302])
	}

	// The automatic relay is suppressed while the metric is still taken.
	machActor := domain.Actor{Kind: domain.ActorMachine, UserID: 1, MachineID: 10, MachineName: "devbox"}
	highCtx := 150000
	inTurnFalse := false
	acks, err := runtimeBeside(svc, repo).PutConnectorSessionMetrics(ctx, machActor, []runtimeapp.ConnectorSessionMetricInput{
		{SessionID: 301, Tool: "codex", ContextUsed: &highCtx, InTurn: &inTurnFalse, Nature: "fill", MetricState: "ok"},
	})
	if err != nil {
		t.Fatalf("PutConnectorSessionMetrics: %v", err)
	}
	if len(acks) != 1 || !acks[0].Taken || acks[0].AutoHandoffTriggered {
		t.Fatalf("expected metric taken without auto-handoff when choices are unreadable, got %+v", acks)
	}
	if _, relayed := repo.handoffs[301]; relayed {
		t.Fatalf("an automatic handoff was created despite the unreadable guard: %+v", repo.handoffs[301])
	}
}
