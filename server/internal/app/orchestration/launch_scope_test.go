package orchestration

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// A launch aimed at another machine leaves nothing behind, and its refusal does not say
// whether that machine exists.
func TestLaunchStaysOnTheMachineOfItsSession(t *testing.T) {
	threads := map[int64]domain.Thread{303: {ID: 303, State: domain.ThreadStateOpen, Scope: domain.ThreadScopePersonal}}
	svc, orchRepo, bus := newSpawnCatalogTestEnv([]domain.Installation{
		{ID: 1, MachineID: 10, Tool: "claude-code", Capabilities: []byte(`{"models":["claude-sonnet-5-5"]}`)},
	}, threads, []domain.Thread{threads[303]})
	ctx := context.Background()
	session := domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: 5, SessionID: 55, MachineID: 11, MachineName: "laptop"}
	machine := domain.Actor{Kind: domain.ActorMachine, UserID: 1, MachineID: 10, MachineName: "workstation", LaunchesElsewhere: true}
	launch := func(actor domain.Actor, target string) error {
		_, err := svc.LaunchSession(ctx, actor, LaunchSessionInput{
			Machine: target, Tool: "claude-code", Level: "standard", Role: "Helper", Brief: "Do this.", Because: "test",
		})
		return err
	}

	elsewhere, unknown := launch(session, "workstation"), launch(session, "nowhere")
	assertRefusal(t, elsewhere, 403, domain.CodeLaunchElsewhere)
	assertRefusal(t, unknown, 403, domain.CodeLaunchElsewhere)
	var a, b *domain.Refusal
	if !errors.As(elsewhere, &a) || !errors.As(unknown, &b) || !reflect.DeepEqual(a, b) {
		t.Fatalf("refusals differ: %+v / %+v", elsewhere, unknown)
	}
	assertRefusal(t, launch(machine, "workstation"), 403, apiv3.CodeSessionRequired)
	assertRefusal(t, launch(machine, ""), 403, apiv3.CodeSessionRequired)
	if len(orchRepo.createdActions) != 0 || len(orchRepo.actions) != 0 || len(bus.events) != 0 {
		t.Fatalf("a refused launch left actions %+v, %+v or events %+v", orchRepo.createdActions, orchRepo.actions, bus.events)
	}

	session.LaunchesElsewhere = true
	if err := launch(session, "workstation"); err != nil {
		t.Fatalf("launch elsewhere, allowed: %v", err)
	}
	session.LaunchesElsewhere, session.MachineName = false, "workstation"
	if err := launch(session, "workstation"); err != nil {
		t.Fatalf("launch on its own machine: %v", err)
	}
}
