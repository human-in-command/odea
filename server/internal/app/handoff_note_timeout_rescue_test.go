package app_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	handoffapp "odea/server/internal/app/handoff"
	launchapp "odea/server/internal/app/launch"
	toolaccountsapp "odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
)

type rescueTestOrchRepo struct {
	*stubOrchRepo
	conflictOnUpdate bool
	replaced         bool
	accounts         []domain.ToolAccount
	installations    []domain.Installation
}

func (r *rescueTestOrchRepo) GetSessionAutoHandoffGuard(context.Context, int64) (domain.AutoHandoffGuard, error) {
	return domain.AutoHandoffGuard{Replaced: r.replaced}, nil
}

func (r *rescueTestOrchRepo) AbandonHandoff(_ context.Context, handoffID int64, _ domain.HandoffAbandonCause, _ string, _ time.Time) (bool, error) {
	for sessionID, handoff := range r.handoffs {
		if handoff.ID == handoffID {
			handoff.State = domain.HandoffStateAbandoned
			r.handoffs[sessionID] = handoff
		}
	}
	return true, nil
}

func (r *rescueTestOrchRepo) ListToolAccountsByOwner(context.Context, int64) ([]domain.ToolAccount, error) {
	return r.accounts, nil
}

func (r *rescueTestOrchRepo) ListInstallationsByMachine(context.Context, int64) ([]domain.Installation, error) {
	return r.installations, nil
}

func (r *rescueTestOrchRepo) GetHandoffByID(_ context.Context, id int64) (domain.Handoff, error) {
	for _, h := range r.handoffs {
		if h.ID == id {
			return h, nil
		}
	}
	return domain.Handoff{}, domain.ErrNotFound
}

func (r *rescueTestOrchRepo) UpdateHandoffNoteAndLaunch(ctx context.Context, handoffID int64, note string, actionID int64, now time.Time) (domain.Handoff, error) {
	if r.conflictOnUpdate {
		return domain.Handoff{}, domain.ErrConflict
	}
	return r.stubOrchRepo.UpdateHandoffNoteAndLaunch(ctx, handoffID, note, actionID, now)
}

func rescueTestSession(sessionID int64) domain.SessionDetail {
	return domain.SessionDetail{
		Session: domain.Session{
			ID:      sessionID,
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
	}
}

func rescueTestService(t *testing.T, handoff domain.Handoff, conflict, sessionEnded bool) (*handoffapp.Service, *rescueTestOrchRepo) {
	t.Helper()
	handoffParams, _ := json.Marshal(map[string]any{"tool": "codex"})
	if handoff.Parameters == nil {
		handoff.Parameters = handoffParams
	}
	inner := &stubOrchRepo{
		handoffs:     map[int64]domain.Handoff{handoff.SessionID: handoff},
		spawnActions: map[int64]domain.Action{},
	}
	repo := &rescueTestOrchRepo{stubOrchRepo: inner, conflictOnUpdate: conflict}
	clk := &stubClock{now: time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)}
	sess := rescueTestSession(handoff.SessionID)
	if sessionEnded {
		ended := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
		sess.EndedAt = &ended
	}
	sessRepo := &stubSessionRepo{sessions: map[int64]domain.SessionDetail{handoff.SessionID: sess}}
	launches := launchapp.NewService(stubTxManager{}, launchapp.Stores{
		Actions:         repo,
		Launches:        repo,
		Handoffs:        repo,
		Authz:           repo,
		ToolAccounts:    repo,
		Installations:   repo,
		ConnectorConfig: repo,
	}, toolaccountsapp.NewService(stubTxManager{}, toolaccountsapp.Stores{
		Actions:         repo,
		Launches:        repo,
		ToolAccounts:    repo,
		Installations:   repo,
		InstallAccounts: repo,
		ConnectorConfig: repo,
		LevelOverrides:  repo,
		Levels:          repo,
	}, nil, sessRepo, &recordingEventBus{}, clk), nil, sessRepo, nil, &recordingEventBus{}, clk)
	svc := handoffapp.NewService(stubTxManager{}, handoffapp.Stores{
		Actions:          repo,
		Launches:         repo,
		HandoffCore:      repo,
		HandoffRelay:     repo,
		HandoffInventory: repo,
		Handoffs:         repo,
		HandoffContext:   repo,
		WarmHibernate:    repo,
		Authz:            repo,
		ToolAccounts:     repo,
		Installations:    repo,
		ConnectorConfig:  repo,
	}, sessRepo, nil, &recordingEventBus{}, clk, launches)
	return svc, repo
}

func TestRescueExpiredHandoff_LaunchesEmergencySuccessor(t *testing.T) {
	due := time.Date(2026, 12, 15, 11, 0, 0, 0, time.UTC)
	for _, trigger := range []string{domain.HandoffTriggerManual, domain.HandoffTriggerAuto} {
		t.Run(trigger, func(t *testing.T) {
			svc, repo := rescueTestService(t, domain.Handoff{
				ID: 9, SessionID: 201, AgentID: 11,
				State: domain.HandoffStateNote, TriggerKind: trigger,
				RequesterHandle: "coord@host", DueAt: &due,
			}, false, false)

			rescued, err := svc.RescueExpiredHandoff(context.Background(), 9)
			if err != nil || !rescued {
				t.Fatalf("RescueExpiredHandoff(%s): rescued=%v err=%v", trigger, rescued, err)
			}
			updated := repo.handoffs[201]
			if updated.State != domain.HandoffStateLaunch {
				t.Fatalf("expected handoff state launch, got %q", updated.State)
			}
			const wantRescueNote = "Odea emergency relaunch: the predecessor did not deposit a handoff note before the deadline."
			if updated.HandoffNote != wantRescueNote {
				t.Fatalf("unexpected stored rescue note: %q", updated.HandoffNote)
			}
			if len(repo.created) != 1 {
				t.Fatalf("expected 1 spawn action, got %d", len(repo.created))
			}
			var params map[string]any
			if err := json.Unmarshal(repo.created[0].Parameters, &params); err != nil {
				t.Fatalf("unmarshal launch params: %v", err)
			}
			instruction, _ := params["instruction"].(string)
			for _, want := range []string{
				"EMERGENCY RELAUNCH",
				"Cause: predecessor did not deposit a handoff note before the deadline.",
				"no handoff note from predecessor",
			} {
				if !strings.Contains(instruction, want) {
					t.Errorf("rescue instruction missing %q\n--- full ---\n%s", want, instruction)
				}
			}
			if params["tool"] != "codex" {
				t.Fatalf("expected stored tool codex, got %v", params["tool"])
			}
		})
	}
}

func TestRescueExpiredHandoff_Guards(t *testing.T) {
	past := time.Date(2026, 12, 15, 11, 0, 0, 0, time.UTC)
	cases := map[string]domain.Handoff{
		"hibernate":   {ID: 2, SessionID: 201, State: domain.HandoffStateNote, TriggerKind: domain.HandoffTriggerHibernate, DueAt: &past},
		"not expired": {ID: 3, SessionID: 201, State: domain.HandoffStateNote, TriggerKind: domain.HandoffTriggerAuto, DueAt: &time.Time{}},
		"wrong state": {ID: 4, SessionID: 201, State: domain.HandoffStateLaunch, TriggerKind: domain.HandoffTriggerManual, DueAt: &past},
	}
	for name, handoff := range cases {
		if name == "not expired" {
			future := time.Date(2026, 12, 15, 13, 0, 0, 0, time.UTC)
			handoff.DueAt = &future
		}
		svc, repo := rescueTestService(t, handoff, false, false)
		rescued, err := svc.RescueExpiredHandoff(context.Background(), handoff.ID)
		if err != nil || rescued {
			t.Fatalf("%s: rescued=%v err=%v, want false/nil", name, rescued, err)
		}
		if len(repo.created) != 0 {
			t.Fatalf("%s: expected no spawn action, got %d", name, len(repo.created))
		}
	}

	svc, repo := rescueTestService(t, domain.Handoff{
		ID: 5, SessionID: 201, State: domain.HandoffStateNote,
		TriggerKind: domain.HandoffTriggerAuto, DueAt: &past,
	}, false, false)
	rescued, err := svc.RescueExpiredHandoff(context.Background(), 999)
	if err != nil || rescued {
		t.Fatalf("unknown handoff: rescued=%v err=%v, want false/nil", rescued, err)
	}
	if len(repo.created) != 0 {
		t.Fatalf("unknown handoff: expected no spawn action, got %d", len(repo.created))
	}

	svc, repo = rescueTestService(t, domain.Handoff{
		ID: 5, SessionID: 201, State: domain.HandoffStateNote,
		TriggerKind: domain.HandoffTriggerAuto, DueAt: &past,
	}, false, true)
	rescued, err = svc.RescueExpiredHandoff(context.Background(), 5)
	if err != nil || rescued {
		t.Fatalf("ended session: rescued=%v err=%v, want false/nil", rescued, err)
	}
	if len(repo.created) != 0 {
		t.Fatalf("ended session: expected no spawn action, got %d", len(repo.created))
	}
}

func TestRescueExpiredHandoff_RefusedRescueReturnsError(t *testing.T) {
	past := time.Date(2026, 12, 15, 11, 0, 0, 0, time.UTC)
	svc, repo := rescueTestService(t, domain.Handoff{
		ID: 9, SessionID: 201, AgentID: 11,
		State: domain.HandoffStateNote, TriggerKind: domain.HandoffTriggerAuto, DueAt: &past,
	}, false, false)
	// Suspend the target provider so rescueHandoffSetup refuses the emergency launch.
	accountID := int64(1)
	repo.accounts = []domain.ToolAccount{
		{ID: accountID, OwnerUserID: 1, Provider: "openai", Suspended: true},
	}
	repo.installations = []domain.Installation{
		{ID: 1, MachineID: 7, Tool: "codex", ToolAccountID: &accountID},
	}

	rescued, err := svc.RescueExpiredHandoff(context.Background(), 9)
	if err == nil || rescued {
		t.Fatalf("refused rescue: rescued=%v err=%v, want false and refusal error", rescued, err)
	}
	if len(repo.created) != 0 {
		t.Fatalf("refused rescue must not create spawn action, got %d", len(repo.created))
	}
}

func TestRescueExpiredHandoff_ConflictLosesToConcurrentDeposit(t *testing.T) {
	past := time.Date(2026, 12, 15, 11, 0, 0, 0, time.UTC)
	svc, repo := rescueTestService(t, domain.Handoff{
		ID: 9, SessionID: 201, State: domain.HandoffStateNote,
		TriggerKind: domain.HandoffTriggerAuto, DueAt: &past,
	}, true, false)

	rescued, err := svc.RescueExpiredHandoff(context.Background(), 9)
	if err != nil || rescued {
		t.Fatalf("conflict: rescued=%v err=%v, want false/nil", rescued, err)
	}
	// The concurrent deposit owns the handoff: it must still be waiting in
	// handoff_note, never flipped to launch by the losing rescue.
	if got := repo.handoffs[201].State; got != domain.HandoffStateNote {
		t.Fatalf("conflict: handoff state %q, want %q", got, domain.HandoffStateNote)
	}
}

func TestDepositHandoffNote_RejectsDoneHandoffWith409(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	svc, _ := rescueTestService(t, domain.Handoff{
		ID: 15, SessionID: 201, AgentID: 11,
		State: domain.HandoffStateDone, TriggerKind: domain.HandoffTriggerAuto,
		DoneAt: &now,
	}, false, false)

	actor := domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: 11, SessionID: 201}
	_, _, err := svc.DepositHandoffNote(context.Background(), actor, 201, "Late note after rescue")
	if domain.HTTPStatusOf(err) != 409 {
		t.Fatalf("expected 409 Conflict, got %v", err)
	}
	if !strings.Contains(err.Error(), "handoff_completed") {
		t.Fatalf("expected handoff_completed refusal, got %v", err)
	}
}

func TestRescueExpiredHandoff_ReplacedSessionIsNotRelaunched(t *testing.T) {
	past := time.Date(2026, 12, 15, 11, 0, 0, 0, time.UTC)
	svc, repo := rescueTestService(t, domain.Handoff{
		ID: 9, SessionID: 201, AgentID: 11,
		State: domain.HandoffStateNote, TriggerKind: domain.HandoffTriggerAuto, DueAt: &past,
	}, false, false)
	repo.replaced = true

	rescued, err := svc.RescueExpiredHandoff(context.Background(), 9)
	if err != nil || rescued || len(repo.created) != 0 {
		t.Fatalf("rescued=%v err=%v spawns=%d, want no successor", rescued, err, len(repo.created))
	}
	if got := repo.handoffs[201].State; got != domain.HandoffStateAbandoned {
		t.Fatalf("handoff state = %q, want abandoned", got)
	}
}
