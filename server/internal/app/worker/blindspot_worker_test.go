package worker

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	workerports "odea/server/internal/ports/worker"
)

func TestRunCreditFailoverTick_IncludesNameAndReasoning(t *testing.T) {
	ctx := context.Background()
	clk := &stubClock{now: time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)}
	bus := &recordingEventBus{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	runScenario := func(t *testing.T, withWaitingHandoff bool) map[string]any {
		t.Helper()
		var activeHandoffID *int64
		var activeState string
		if withWaitingHandoff {
			hid := int64(88)
			activeHandoffID = &hid
			activeState = domain.HandoffStateNote
		}
		acc2ID := int64(2)
		utilWall := 100.0
		utilOK := 10.0
		recentMsg := clk.now.Add(-2 * time.Minute)
		originTID := int64(42)

		repo := &stubWorkerRepo{
			owners:     []int64{1},
			autoSwitch: map[int64]bool{1: true},
			toolAccounts: map[int64][]domain.ToolAccount{
				1: {
					{ID: 1, OwnerUserID: 1, Provider: "anthropic", Type: "subscription", Key: "anth-1"},
					{ID: 2, OwnerUserID: 1, Provider: "google", Type: "subscription", Key: "gem-1"},
				},
			},
			quotas: map[int64][]domain.QuotaWindow{
				1: {
					{ToolAccountID: 1, Scope: "", WindowName: "5h", Utilization: &utilWall, MeasuredAt: clk.now},
					{ToolAccountID: 2, Scope: "", WindowName: "5h", Utilization: &utilOK, MeasuredAt: clk.now},
				},
			},
			installations: map[int64][]domain.Installation{
				1: {
					{
						ID:            10,
						MachineID:     4,
						Tool:          "gemini",
						ToolAccountID: &acc2ID,
						Capabilities:  json.RawMessage(`{"present":{"odea/host.session.spawn":{"via":"cli"}},"models":[{"id":"gemini-4-hydrogen-high"}]}`),
					},
				},
			},
			creditSess: map[int64][]workerports.CreditSession{
				1: {
					{
						SessionID:            301,
						AgentID:              21,
						AgentName:            "coder",
						AgentType:            "claude-code",
						MachineID:            4,
						MachineName:          "dev-host",
						OwnerUserID:          1,
						Code:                 "c301",
						Role:                 "backend-dev",
						Adapter:              "claude-code",
						Model:                "claude-sonnet-5-5",
						Reasoning:            "high",
						Repo:                 "org/proj",
						CWD:                  "/srv/proj",
						StartedAt:            clk.now.Add(-20 * time.Minute),
						WaitingSince:         &recentMsg,
						HasActiveHandoff:     withWaitingHandoff,
						ActiveHandoffID:      activeHandoffID,
						ActiveHandoffState:   activeState,
						LaunchedByAgora:      true,
						LaunchOriginThreadID: &originTID,
					},
				},
			},
		}
		inTurnFalse := false
		eph := &failoverStubEphemeral{
			presences: map[int64]ports.SessionPresence{
				301: {SessionID: 301, InTurn: &inTurnFalse},
			},
		}
		svc := newTestService(stubTxManager{}, repo.stores(), bus, eph, clk, logger, DefaultConfig())
		if _, err := svc.RunCreditFailoverTick(ctx); err != nil {
			t.Fatalf("RunCreditFailoverTick: %v", err)
		}
		if len(repo.actions) != 1 {
			t.Fatalf("expected 1 spawn action, got %d", len(repo.actions))
		}
		var params map[string]any
		if err := json.Unmarshal(repo.actions[0].Parameters, &params); err != nil {
			t.Fatalf("unmarshal spawn params: %v", err)
		}
		return params
	}

	t.Run("rescue launch", func(t *testing.T) {
		params := runScenario(t, true)
		if params["name"] != "backend-dev" {
			t.Fatalf("expected name=backend-dev in rescue launch, got %v", params["name"])
		}
		if params["reasoning"] != "high" {
			t.Fatalf("expected reasoning=high in rescue launch, got %v", params["reasoning"])
		}
	})

	t.Run("wall launch", func(t *testing.T) {
		params := runScenario(t, false)
		if params["name"] != "backend-dev" {
			t.Fatalf("expected name=backend-dev in wall launch, got %v", params["name"])
		}
		if params["reasoning"] != "high" {
			t.Fatalf("expected reasoning=high in wall launch, got %v", params["reasoning"])
		}
	})
}

func TestWorkerConfig_WithDefaultsSetsEndWithoutThreadGrace(t *testing.T) {
	cfg := (Config{}).withDefaults()
	if cfg.EndWithoutThreadGrace != 30*time.Minute {
		t.Fatalf("expected default EndWithoutThreadGrace=30m, got %v", cfg.EndWithoutThreadGrace)
	}
}

func TestRunEndWithoutThreadTick_PersistsAcrossRestartAndClearsOnActiveThread(t *testing.T) {
	ctx := context.Background()
	t0 := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	clk := &stubClock{now: t0}
	bus := &recordingEventBus{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	originTID := int64(90)
	pid := 7777
	repo := &stubWorkerRepo{
		threadless: []workerports.ThreadlessSession{
			{
				SessionID:            401,
				AgentID:              31,
				AgentName:            "worker-a",
				MachineID:            8,
				MachineName:          "node-1",
				Code:                 "w401",
				Adapter:              "claude-code",
				AgentType:            "claude-code",
				SessionKey:           "sk-401",
				PID:                  &pid,
				CWD:                  "/srv/work",
				StartedAt:            t0.Add(-1 * time.Hour),
				LaunchOriginThreadID: &originTID,
			},
		},
		activeThreadSessionID: map[int64]bool{},
		endPromptAt:           map[int64]*time.Time{},
		spawnActions: map[int64]domain.Action{
			401: {
				ID:     501,
				Result: json.RawMessage(`{"job":"job-401"}`),
			},
		},
	}

	// First instance warns once and persists end_prompt_at.
	svc1 := newTestService(stubTxManager{}, repo.stores(), bus, nil, clk, logger, Config{})
	if n, err := svc1.RunEndWithoutThreadTick(ctx); err != nil || n != 1 {
		t.Fatalf("first tick: n=%d err=%v", n, err)
	}
	if repo.endPromptAt[401] == nil || !repo.endPromptAt[401].Equal(t0) {
		t.Fatalf("expected end_prompt_at=%v, got %v", t0, repo.endPromptAt[401])
	}
	if len(repo.sysMessages) != 1 {
		t.Fatalf("expected 1 end_warned message, got %d", len(repo.sysMessages))
	}

	// Simulate server restart with a brand-new Service after 10 minutes (< 30m grace):
	// must NOT re-emit end_warned and must NOT terminate yet.
	clk.now = t0.Add(10 * time.Minute)
	svc2 := newTestService(stubTxManager{}, repo.stores(), bus, nil, clk, logger, Config{})
	if n, err := svc2.RunEndWithoutThreadTick(ctx); err != nil || n != 0 {
		t.Fatalf("post-restart mid-grace tick: n=%d err=%v", n, err)
	}
	if len(repo.sysMessages) != 1 || len(repo.actions) != 0 {
		t.Fatalf("expected no duplicate warning and no terminate yet; msgs=%d actions=%d", len(repo.sysMessages), len(repo.actions))
	}

	// Session regains an open thread: end_prompt_at must be cleared.
	repo.activeThreadSessionID[401] = true
	clk.now = t0.Add(15 * time.Minute)
	if n, err := svc2.RunEndWithoutThreadTick(ctx); err != nil || n != 0 {
		t.Fatalf("active-thread tick: n=%d err=%v", n, err)
	}
	if repo.endPromptAt[401] != nil {
		t.Fatalf("expected end_prompt_at cleared when session has open thread, got %v", repo.endPromptAt[401])
	}

	// Session becomes threadless again: warns at t0+20m, then terminates at t0+51m with job from spawn action.
	repo.activeThreadSessionID[401] = false
	clk.now = t0.Add(20 * time.Minute)
	if n, err := svc2.RunEndWithoutThreadTick(ctx); err != nil || n != 1 {
		t.Fatalf("re-warn tick: n=%d err=%v", n, err)
	}

	// Restart again right before grace expires, then advance past 30m from t0+20m.
	clk.now = t0.Add(51 * time.Minute)
	svc3 := newTestService(stubTxManager{}, repo.stores(), bus, nil, clk, logger, Config{})
	if n, err := svc3.RunEndWithoutThreadTick(ctx); err != nil || n != 1 {
		t.Fatalf("grace-elapsed tick: n=%d err=%v", n, err)
	}
	if len(repo.actions) != 1 {
		t.Fatalf("expected 1 terminate action, got %d", len(repo.actions))
	}
	var params map[string]any
	if err := json.Unmarshal(repo.actions[0].Parameters, &params); err != nil {
		t.Fatalf("unmarshal terminate params: %v", err)
	}
	if params["mode"] != "launch" || params["job"] != "job-401" || params["launch"] != float64(501) {
		t.Fatalf("expected launch mode with job-401, got %v", params)
	}
}

func TestSweepHandoffs_GentleEndUsesTerminatePayloadBuilder(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 3, 13, 0, 0, 0, time.UTC)
	clk := &stubClock{now: now}
	bus := &recordingEventBus{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	originTID := int64(95)
	repo := &stubWorkerRepo{
		pendingEnds: []workerports.PendingHandoffEnd{
			{
				ID:              12,
				SessionID:       601,
				AgentID:         41,
				MachineID:       9,
				Adapter:         "claude-code",
				AgentType:       "claude-code",
				SessionKey:      "sk-601",
				Code:            "h601",
				CWD:             "/srv/handoff",
				WaitEndsAt:      now.Add(-10 * time.Minute),
				LaunchedByAgora: true,
				OriginThreadID:  &originTID,
			},
		},
		spawnActions: map[int64]domain.Action{
			601: {
				ID:     701,
				Result: json.RawMessage(`{"job":"job-handoff-601"}`),
			},
		},
	}

	svc := newTestService(stubTxManager{}, repo.stores(), bus, nil, clk, logger, DefaultConfig())
	n, _, err := svc.sweepHandoffs(ctx, now)
	if err != nil || n != 1 {
		t.Fatalf("sweepHandoffs: n=%d err=%v", n, err)
	}
	if len(repo.actions) != 1 {
		t.Fatalf("expected 1 gentle-end terminate action, got %d", len(repo.actions))
	}
	var params map[string]any
	if err := json.Unmarshal(repo.actions[0].Parameters, &params); err != nil {
		t.Fatalf("unmarshal gentle-end params: %v", err)
	}
	if params["mode"] != "launch" || params["job"] != "job-handoff-601" || params["handoff_id"] != float64(12) {
		t.Fatalf("expected launch mode with job-handoff-601 and handoff_id=12, got %v", params)
	}
}
