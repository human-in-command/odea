package handoff

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// A machine token alone acts on the sessions of its own machine; a session asks the
// handoff of one that runs elsewhere only when its machine may launch there.
func TestSessionActionsStayOnTheirMachine(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	sessRepo := &lot1aSessionRepo{sessions: map[int64]domain.SessionDetail{
		200: {
			Session:   domain.Session{ID: 200, AgentID: 2, Code: "work1", Adapter: "claude-code", LastSeenAt: now},
			AgentName: "worker", AgentType: "claude-code", MachineID: 10, MachineName: "devbox", OwnerUserID: 1,
		},
	}}
	orchRepo := &lot1aOrchRepo{
		handoffs:   map[int64]domain.Handoff{200: {ID: 7, SessionID: 200, State: domain.HandoffStateNote}},
		termStates: map[int64]domain.SessionTerminationState{200: {LastSeenAt: now}},
	}
	svc := newTestService(stubTxManager{}, lot1aStores(orchRepo), nil, sessRepo, &recordingEventBus{}, &stubClock{now: now})
	machine := domain.Actor{Kind: domain.ActorMachine, UserID: 1, MachineID: 11, MachineName: "laptop", LaunchesElsewhere: true}
	session := domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: 9, SessionID: 90, MachineID: 11, MachineName: "laptop"}

	_, err := svc.RequestHandoff(ctx, machine, 200, RequestHandoffInput{Reason: "relay", HandoffNote: "Do this."})
	assertRefusal(t, err, 403, apiv3.CodeForeignSession)
	_, err = svc.RequestHandoff(ctx, session, 200, RequestHandoffInput{Reason: "relay", HandoffNote: "Do this."})
	assertRefusal(t, err, 403, domain.CodeLaunchElsewhere)
	_, _, err = svc.DepositHandoffNote(ctx, machine, 200, "Do this.")
	assertRefusal(t, err, 403, apiv3.CodeForeignSession)
	_, err = svc.launches.SetSessionEffort(ctx, machine, 200, "low", 0)
	assertRefusal(t, err, 403, apiv3.CodeForeignSession)
	_, err = svc.launches.TerminateSession(ctx, machine, 200, "nope")
	assertRefusal(t, err, 403, domain.CodeNotLauncher)
	if len(orchRepo.createdActions) != 0 {
		t.Fatalf("a refused gesture left actions: %+v", orchRepo.createdActions)
	}

	machine.MachineID, machine.MachineName = 10, "devbox"
	if _, err := svc.launches.TerminateSession(ctx, machine, 200, "asked on the machine"); err != nil {
		t.Fatalf("a machine ends its own session: %v", err)
	}
}
