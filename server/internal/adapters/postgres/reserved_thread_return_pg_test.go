package postgres_test

import (
	"fmt"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/server/internal/testorchestration"
)

type accountBox struct {
	user, machine, agent int64
}

func (bench *structureBench) strangerBox() accountBox {
	bench.t.Helper()
	machine := bench.id(`INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box-bob', 'machine') RETURNING id`, bench.stranger)
	agent := bench.id(`INSERT INTO agents (machine_id, name, agent_type, repo) VALUES ($1, 'codex-bob', 'codex', 'example/repo') RETURNING id`, machine)
	return accountBox{user: bench.stranger, machine: machine, agent: agent}
}

func (bench *structureBench) declareOn(box accountBox, code string) int64 {
	bench.t.Helper()
	created, err := bench.sessionRepo().CreateSession(bench.ctx, domain.Session{
		AgentID: box.agent, Code: code, Adapter: "codex", WakeMode: domain.WakeModePush, StartedAt: bench.now, LastSeenAt: bench.now,
	})
	if err != nil {
		bench.t.Fatalf("declare %s: %v", code, err)
	}
	return created.ID
}

func (bench *structureBench) launchFrom(box accountBox, thread int64) int64 {
	bench.t.Helper()
	installation := bench.id(`INSERT INTO installations (machine_id, tool, version) VALUES ($1, 'codex', '1.0.0')
		ON CONFLICT (machine_id, tool) DO UPDATE SET version = EXCLUDED.version RETURNING id`, box.machine)
	action, err := bench.launches().CreateAction(bench.ctx, domain.Action{
		Type: domain.ActionTypeSessionSpawn, RequesterKind: domain.RequesterKindHuman, RequesterHandle: "launcher", OriginThreadID: &thread,
		TargetInstallationID: &installation, State: domain.ActionStateRequested, RequestedAt: bench.now,
		Parameters: fmt.Appendf(nil, `{"machine_id":%d}`, box.machine),
	})
	if err != nil {
		bench.t.Fatalf("create a launch: %v", err)
	}
	return action.ID
}

func (bench *structureBench) arriveFrom(box accountBox, action int64, code string) int64 {
	bench.t.Helper()
	launched, err := bench.sessionRepo().GetSessionByID(bench.ctx, bench.declareOn(box, code))
	if err != nil {
		bench.t.Fatalf("read session %s: %v", code, err)
	}
	launches := testorchestration.New(postgres.NewTxManager(bench.pool), bench.launches(), postgres.NewMachineRepo(bench.pool), bench.sessionRepo(), nil, nil, ports.RealClock{})
	if err := launches.AttachDeclaredSession(bench.ctx, box.machine, launched, &action); err != nil {
		bench.t.Fatalf("attach session %s: %v", code, err)
	}
	if attached := bench.id(`SELECT count(*) FROM actions WHERE id = $1 AND target_session_id = $2`, action, launched.ID); attached != 1 {
		bench.t.Fatalf("the launch of %s did not succeed", code)
	}
	return launched.ID
}

func (bench *structureBench) relieve(box accountBox, pred, succ int64) {
	bench.t.Helper()
	due := bench.now.Add(time.Hour)
	request, err := bench.launches().CreateHandoff(bench.ctx, domain.Handoff{
		SessionID: pred, AgentID: box.agent, State: domain.HandoffStateLaunch, RequesterKind: domain.RequesterKindOperator, RequesterHandle: "Odea",
		OwnerUserID: &box.user, HandoffNote: "carry on", Parameters: []byte(`{"credit_switch":true}`), RequestedAt: bench.now, DueAt: &due, TriggerKind: "auto",
	})
	if err != nil {
		bench.t.Fatalf("request the relief of %d: %v", pred, err)
	}
	done, _, err := bench.launches().CompleteHandoffAttachment(bench.ctx, request.ID, pred, box.agent, succ, "relay", nil, bench.now)
	if err != nil || !done {
		bench.t.Fatalf("relieve %d with %d: done=%v, %v", pred, succ, done, err)
	}
}

func TestALaunchFromOutsideDoesNotEnterAThreadReservedSincePG(t *testing.T) {
	_, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	desk := domain.PlanParticipant{Party: domain.PlanPartySeat, Seat: "desk", Entry: domain.PlanParticipantPresent}
	owner := domain.PlanParticipant{Party: domain.PlanPartyOwner, Entry: domain.PlanParticipantPresent}
	crew := bench.install(presentPlan(desk), nil)
	thread := bench.standing(crew)
	outside, own := bench.strangerBox(), accountBox{user: bench.user, machine: bench.machine, agent: bench.claude}
	before, late, mine := bench.launchFrom(outside, thread), bench.launchFrom(outside, thread), bench.launchFrom(own, thread)
	bench.present(thread, bench.arriveFrom(outside, before, "aaaaa"))

	bench.follow(crew, bench.create(presentPlan(owner, desk), nil))
	bench.present(thread)
	refused := bench.arriveFrom(outside, late, "bbbbb")
	bench.present(thread)
	if seen := bench.id(`SELECT count(*) FROM thread_receipts WHERE thread_id = $1 AND session_id = $2`, thread, refused); seen != 0 {
		t.Error("the session from outside has a receipt in the thread")
	}
	bench.present(thread, bench.arriveFrom(own, mine, "ccccc"))
}

func TestAReliefFromOutsideDoesNotGetBackAReservedThreadPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	desk := domain.PlanParticipant{Party: domain.PlanPartySeat, Seat: "desk", Entry: domain.PlanParticipantPresent}
	owner := domain.PlanParticipant{Party: domain.PlanPartyOwner, Entry: domain.PlanParticipantPresent}
	crew := bench.install(presentPlan(desk), nil)
	reserved := bench.standing(crew)
	plain := bench.id(`INSERT INTO threads (subject, created_by, scope, owner_user_id) VALUES ('Plain', $1, 'personal', $2) RETURNING id`, bench.claude, bench.user)
	outside := bench.strangerBox()
	original, refused, replacement := bench.declareOn(outside, "aaaaa"), bench.declareOn(outside, "bbbbb"), bench.declareOn(outside, "ccccc")
	for _, thread := range []int64{reserved, plain} {
		pgExec(t, ctx, bench.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role) VALUES ($1, $2, $3, 'member')`, thread, outside.agent, original)
		pgExec(t, ctx, bench.pool, `INSERT INTO thread_receipts (session_id, thread_id, received_upto, mode) VALUES ($1, $2, 0, 'push')`, original, thread)
	}
	bench.relieve(outside, original, refused)
	bench.present(reserved, refused)

	bench.follow(crew, bench.create(presentPlan(owner, desk), nil))
	pgExec(t, ctx, bench.pool, `DELETE FROM thread_participants WHERE thread_id = $1 AND session_id = $2`, plain, refused)
	bench.relieve(outside, refused, replacement)
	bench.present(reserved)
	bench.present(plain, replacement)
}
