package postgres_test

import (
	"testing"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestARetriedLaunchKeepsItsAgreementAndAStopHasNonePG(t *testing.T) {
	ctx, bench := newObservingBench(t)
	desk := bench.declare("aaaaa")
	crew := bench.team()
	bench.hold(crew, desk, "desk")
	agreement := bench.keep(crew, bench.thread("One task", desk, desk), desk, domain.CrewMember{Party: domain.PlanPartyOwner})
	actions := postgres.NewOrchestrationRepo(bench.pool)
	create := func(kind string, parent, agreed *int64) domain.Action {
		t.Helper()
		action, err := actions.CreateAction(ctx, domain.Action{
			Type: kind, TargetSessionID: &desk, RequesterKind: domain.RequesterKindOperator, RequesterHandle: "Odea",
			ParentActionID: parent, AgreementID: agreed, RequestedAt: bench.now,
		})
		if err != nil {
			t.Fatalf("create %s: %v", kind, err)
		}
		return action
	}
	launch := create(domain.ActionTypeSessionSpawn, nil, &agreement.ID)
	retry := create(domain.ActionTypeSessionSpawn, &launch.ID, nil)
	stop := create(domain.ActionTypeSessionTerminate, &launch.ID, nil)
	kept := func(action domain.Action) (agreed int64) {
		t.Helper()
		if err := bench.pool.QueryRow(ctx, `SELECT COALESCE(agreement_id, 0) FROM actions WHERE id = $1`, action.ID).Scan(&agreed); err != nil {
			t.Fatalf("read action %d: %v", action.ID, err)
		}
		return agreed
	}
	if kept(retry) != agreement.ID || kept(stop) != 0 {
		t.Errorf("retry = %d, stop = %d, want %d and none", kept(retry), kept(stop), agreement.ID)
	}
}
