package worker

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	workerports "odea/server/internal/ports/worker"
)

func TestActiveHandoffAbandonDecision_LaunchRejected(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	reason, _, silent, skip, rescued := (&Service{}).activeHandoffAbandonDecision(
		context.Background(),
		workerports.ActiveHandoff{
			State:        domain.HandoffStateLaunch,
			ActionState:  domain.ActionStateRejected,
			ActionResult: []byte(`{"status":"rejected","detail":"folder /repo/.claude/worktrees/test missing on this machine (deleted?)"}`),
			ActionID:     func() *int64 { v := int64(42); return &v }(),
			DueAt:        nil,
		},
		now,
	)
	if reason == "" {
		t.Fatal("expected non-empty reason, got empty string")
	}
	if !strings.Contains(reason, "Successor launch action 42 ended in state rejected: folder /repo/.claude/worktrees/test missing on this machine (deleted?)") {
		t.Errorf("unexpected reason: %s", reason)
	}
	if silent || skip || rescued {
		t.Fatal("expected not silent/skip/rescued")
	}
}

func TestActiveHandoffAbandonDecision_LaunchFailed(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	reason, _, silent, skip, rescued := (&Service{}).activeHandoffAbandonDecision(
		context.Background(),
		workerports.ActiveHandoff{
			State:        domain.HandoffStateLaunch,
			ActionState:  domain.ActionStateFailed,
			ActionResult: []byte(`{"status":"failed","error":"exit code 1"}`),
			ActionID:     func() *int64 { v := int64(7); return &v }(),
			DueAt:        nil,
		},
		now,
	)
	if reason == "" {
		t.Fatal("expected non-empty reason")
	}
	if !strings.Contains(reason, "Successor launch action 7 ended in state failed: exit code 1") {
		t.Errorf("unexpected reason: %s", reason)
	}
	if silent || skip || rescued {
		t.Fatal("expected not silent/skip/rescued")
	}
}

func TestActiveHandoffAbandonDecision_LaunchCancelledNoDetail(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	reason, _, silent, skip, rescued := (&Service{}).activeHandoffAbandonDecision(
		context.Background(),
		workerports.ActiveHandoff{
			State:        domain.HandoffStateLaunch,
			ActionState:  domain.ActionStateCancelled,
			ActionResult: []byte(`{"status":"cancelled"}`),
			ActionID:     func() *int64 { v := int64(1); return &v }(),
			DueAt:        nil,
		},
		now,
	)
	if reason == "" {
		t.Fatal("expected non-empty reason")
	}
	if !strings.Contains(reason, "Successor launch action 1 ended in state cancelled, no detail was given.") {
		t.Errorf("unexpected reason: %s", reason)
	}
	if silent || skip || rescued {
		t.Fatal("expected not silent/skip/rescued")
	}
}

func TestActiveHandoffAbandonDecision_LaunchNonTerminalState(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	reason, _, silent, skip, rescued := (&Service{}).activeHandoffAbandonDecision(
		context.Background(),
		workerports.ActiveHandoff{
			State:        domain.HandoffStateLaunch,
			ActionState:  domain.ActionStateDone,
			ActionResult: []byte(`{"session_id": 5}`),
			ActionID:     nil,
			DueAt:        nil,
		},
		now,
	)
	if reason != "" {
		t.Errorf("expected empty reason for non-terminal state, got: %s", reason)
	}
	if silent || skip || rescued {
		t.Fatal("expected not silent/skip/rescued for non-terminal state")
	}
}

func TestLaunchActionAbandonReason_WithoutActionIDCarriesDetail(t *testing.T) {
	reason := launchActionAbandonReason(workerports.ActiveHandoff{
		ActionState:  domain.ActionStateRejected,
		ActionResult: []byte(`{"detail":"folder /gone missing on this machine (deleted?)"}`),
	})
	if !strings.Contains(reason, "Successor launch action ended in state rejected: folder /gone missing on this machine (deleted?)") {
		t.Errorf("unexpected reason: %s", reason)
	}
}

func TestLaunchActionAbandonReason_EmptyNullAndInvalidResult(t *testing.T) {
	actionID := func() *int64 { v := int64(9); return &v }()
	cases := []struct {
		name   string
		result []byte
	}{
		{"empty", nil},
		{"null", []byte(`null`)},
		{"invalid", []byte(`{not json`)},
	}
	for _, tc := range cases {
		reason := launchActionAbandonReason(workerports.ActiveHandoff{
			ActionState:  domain.ActionStateFailed,
			ActionResult: tc.result,
			ActionID:     actionID,
		})
		want := "Successor launch action 9 ended in state failed, no detail was given."
		if reason != want {
			t.Errorf("%s: reason = %q, want %q", tc.name, reason, want)
		}
	}
}

func TestBoundLaunchDetail(t *testing.T) {
	short := "folder /gone missing"
	if got := boundLaunchDetail(short); got != short {
		t.Errorf("short detail was modified: %q", got)
	}
	long := strings.Repeat("a", 500)
	got := boundLaunchDetail(long)
	if len(got) != launchDetailMaxBytes+3 { // cut text plus the 3-byte mark
		t.Errorf("bounded detail length = %d, want %d", len(got), launchDetailMaxBytes+3)
	}
	if !strings.HasSuffix(got, "…") {
		t.Errorf("bounded detail misses the cut mark: %q", got)
	}
	// A multi-byte detail is cut on a rune boundary: the result stays valid UTF-8.
	multi := strings.Repeat("é", 400) // 800 bytes
	gotMulti := boundLaunchDetail(multi)
	if !utf8.ValidString(gotMulti) {
		t.Errorf("bounded multi-byte detail is not valid UTF-8")
	}
	if !strings.HasSuffix(gotMulti, "…") {
		t.Errorf("bounded multi-byte detail misses the cut mark")
	}
}

func TestActiveHandoffAbandonDecision_DepositedNoteWaitsForPace(t *testing.T) {
	now := time.Date(2026, 12, 27, 1, 0, 0, 0, time.UTC)
	past := now.Add(-10 * time.Minute)
	reason, _, silent, skip, rescued := (&Service{}).activeHandoffAbandonDecision(
		context.Background(),
		workerports.ActiveHandoff{
			State:         domain.HandoffStateNote,
			DueAt:         &past,
			TriggerKind:   domain.HandoffTriggerAuto,
			NoteDeposited: true,
		},
		now,
	)
	if reason != "" || silent || skip || rescued {
		t.Fatalf("deposited note waiting for pace must not be rescued or abandoned, got reason=%q silent=%v skip=%v rescued=%v",
			reason, silent, skip, rescued)
	}

	reason, _, silent, skip, rescued = (&Service{}).activeHandoffAbandonDecision(
		context.Background(),
		workerports.ActiveHandoff{
			State:         domain.HandoffStateNote,
			SessionEnded:  true,
			DueAt:         &past,
			TriggerKind:   domain.HandoffTriggerAuto,
			NoteDeposited: true,
		},
		now,
	)
	if reason == "" || !silent || skip || rescued {
		t.Fatalf("ended session with deposited note must still silently cancel, got reason=%q silent=%v skip=%v rescued=%v",
			reason, silent, skip, rescued)
	}
}

type pendingEndSweepRepo struct {
	*stubWorkerRepo
	completedIDs []int64
	modes        []string
	actions      []domain.Action
}

func (r *pendingEndSweepRepo) CompletePendingHandoffEnd(_ context.Context, handoffID int64, endMode string, _ *int64) (bool, error) {
	r.completedIDs = append(r.completedIDs, handoffID)
	r.modes = append(r.modes, endMode)
	return true, nil
}

func (r *pendingEndSweepRepo) CreateWorkerAction(_ context.Context, act domain.Action) (domain.Action, error) {
	act.ID = int64(len(r.actions) + 100)
	r.actions = append(r.actions, act)
	return act, nil
}

type inTurnPresenceEphemeral struct {
	*failoverStubEphemeral
	inTurn bool
}

func (e *inTurnPresenceEphemeral) GetPresence(_ context.Context, _ int64) (*ports.SessionPresence, error) {
	inTurn := e.inTurn
	return &ports.SessionPresence{InTurn: &inTurn}, nil
}

func TestFinishPendingHandoffEnd_ImmediateVsGentle(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	waitSince := now.Add(-10 * time.Second)
	cfg := DefaultConfig()
	cfg.HandoffGentleEndMaxWait = 5 * time.Minute
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	eph := &inTurnPresenceEphemeral{failoverStubEphemeral: &failoverStubEphemeral{}, inTurn: true}

	t.Run("immediate end terminates even while session is in turn", func(t *testing.T) {
		repo := &pendingEndSweepRepo{stubWorkerRepo: &stubWorkerRepo{}}
		stores := repo.stores()
		stores.HandoffSweep = repo
		stores.Actions = repo
		svc := newTestService(stubTxManager{}, stores, &recordingEventBus{}, eph, &stubClock{now: now}, logger, cfg)

		done, act, err := svc.finishPendingHandoffEnd(context.Background(), workerports.PendingHandoffEnd{
			ID:              1,
			SessionID:       42,
			AgentID:         7,
			MachineID:       3,
			Adapter:         "claude-code",
			Code:            "ab12c",
			WaitEndsAt:      waitSince,
			ImmediateEnd:    true,
			LaunchedByAgora: true,
		}, now)
		if err != nil || !done {
			t.Fatalf("finishPendingHandoffEnd(immediate): done=%v err=%v, want true/nil", done, err)
		}
		if act.Type != domain.ActionTypeSessionTerminate || len(repo.actions) != 1 {
			t.Fatalf("expected 1 terminate action, got act=%+v actions=%d", act, len(repo.actions))
		}
		if len(repo.modes) != 1 || repo.modes[0] != "terminated" {
			t.Fatalf("completed modes = %v, want [terminated]", repo.modes)
		}
	})

	t.Run("gentle end waits while session is in turn before max wait", func(t *testing.T) {
		repo := &pendingEndSweepRepo{stubWorkerRepo: &stubWorkerRepo{}}
		stores := repo.stores()
		stores.HandoffSweep = repo
		stores.Actions = repo
		svc := newTestService(stubTxManager{}, stores, &recordingEventBus{}, eph, &stubClock{now: now}, logger, cfg)

		done, act, err := svc.finishPendingHandoffEnd(context.Background(), workerports.PendingHandoffEnd{
			ID:              2,
			SessionID:       43,
			AgentID:         7,
			MachineID:       3,
			Adapter:         "claude-code",
			Code:            "cd34e",
			WaitEndsAt:      waitSince,
			ImmediateEnd:    false,
			LaunchedByAgora: true,
		}, now)
		if err != nil || done || act.ID != 0 {
			t.Fatalf("finishPendingHandoffEnd(gentle in_turn): done=%v act=%+v err=%v, want false/zero/nil", done, act, err)
		}
		if len(repo.actions) != 0 || len(repo.completedIDs) != 0 {
			t.Fatalf("expected no action or completion while in_turn, got actions=%d completed=%v", len(repo.actions), repo.completedIDs)
		}
	})

	t.Run("turn that never ends is stopped at 5 minutes via RunHandoffEndsTick", func(t *testing.T) {
		clk := &stubClock{now: waitSince.Add(4*time.Minute + 59*time.Second)}
		repo := &pendingEndSweepRepo{stubWorkerRepo: &stubWorkerRepo{
			pendingEnds: []workerports.PendingHandoffEnd{{
				ID:              3,
				SessionID:       44,
				AgentID:         7,
				MachineID:       3,
				Adapter:         "opencode",
				Code:            "ef56g",
				WaitEndsAt:      waitSince,
				LaunchedByAgora: true,
			}},
		}}
		stores := repo.stores()
		stores.HandoffSweep = repo
		stores.Actions = repo
		svc := newTestService(stubTxManager{}, stores, &recordingEventBus{}, eph, clk, logger, cfg)

		count, err := svc.RunHandoffEndsTick(context.Background())
		if err != nil || count != 0 || len(repo.actions) != 0 {
			t.Fatalf("at 4m59s: count=%d actions=%d err=%v, want 0/0/nil", count, len(repo.actions), err)
		}

		clk.now = waitSince.Add(5 * time.Minute)
		count, err = svc.RunHandoffEndsTick(context.Background())
		if err != nil || count != 1 {
			t.Fatalf("at 5m00s: count=%d err=%v, want 1/nil", count, err)
		}
		if len(repo.actions) != 1 || repo.actions[0].Type != domain.ActionTypeSessionTerminate {
			t.Fatalf("at 5m00s: expected 1 terminate action, got %+v", repo.actions)
		}
		if len(repo.modes) != 1 || repo.modes[0] != "terminated" {
			t.Fatalf("completed modes = %v, want [terminated]", repo.modes)
		}
	})

	t.Run("normal idle session ends before 5 minutes", func(t *testing.T) {
		idleEph := &inTurnPresenceEphemeral{failoverStubEphemeral: &failoverStubEphemeral{}, inTurn: false}
		repo := &pendingEndSweepRepo{stubWorkerRepo: &stubWorkerRepo{}}
		stores := repo.stores()
		stores.HandoffSweep = repo
		stores.Actions = repo
		svc := newTestService(stubTxManager{}, stores, &recordingEventBus{}, idleEph, &stubClock{now: now}, logger, cfg)

		done, act, err := svc.finishPendingHandoffEnd(context.Background(), workerports.PendingHandoffEnd{
			ID:              4,
			SessionID:       45,
			AgentID:         7,
			MachineID:       3,
			Adapter:         "claude-code",
			Code:            "gh78i",
			WaitEndsAt:      waitSince,
			LaunchedByAgora: true,
		}, now)
		if err != nil || !done || act.Type != domain.ActionTypeSessionTerminate {
			t.Fatalf("idle finishPendingHandoffEnd: done=%v act=%+v err=%v", done, act, err)
		}
	})

	t.Run("external session not launched by Odea is marked replaced without termination", func(t *testing.T) {
		repo := &pendingEndSweepRepo{stubWorkerRepo: &stubWorkerRepo{}}
		stores := repo.stores()
		stores.HandoffSweep = repo
		stores.Actions = repo
		svc := newTestService(stubTxManager{}, stores, &recordingEventBus{}, eph, &stubClock{now: now}, logger, cfg)

		done, act, err := svc.finishPendingHandoffEnd(context.Background(), workerports.PendingHandoffEnd{
			ID:              5,
			SessionID:       46,
			AgentID:         7,
			MachineID:       3,
			Adapter:         "claude-code",
			Code:            "ij90k",
			WaitEndsAt:      waitSince,
			LaunchedByAgora: false,
			SuccessorLabel:  "dev@host#succ",
		}, now)
		if err != nil || !done || act.ID != 0 {
			t.Fatalf("external finishPendingHandoffEnd: done=%v act=%+v err=%v", done, act, err)
		}
		if len(repo.actions) != 0 {
			t.Fatalf("external session must not be terminated, got %+v", repo.actions)
		}
		if len(repo.modes) != 1 || repo.modes[0] != "marked" {
			t.Fatalf("completed modes = %v, want [marked]", repo.modes)
		}
		if len(repo.breadcrumbs) != 1 || !strings.Contains(repo.breadcrumbs[0], "dev@host#succ") {
			t.Fatalf("expected relayed breadcrumb, got %+v", repo.breadcrumbs)
		}
	})
}
