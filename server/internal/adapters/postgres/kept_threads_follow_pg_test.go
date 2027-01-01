package postgres_test

import (
	"slices"
	"testing"
	"time"

	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
)

func presentPlan(parties ...domain.PlanParticipant) domain.StructurePlan {
	plan := supportPlan("")
	night := nightPlan().Seats[0]
	night.Above = "desk"
	plan.Seats = append(plan.Seats, night)
	everyone := plan.Threads[0]
	everyone.Key, everyone.Name, everyone.Documents = "everyone", "Everyone", nil
	everyone.Participants = append(slices.Clone(everyone.Participants), domain.PlanParticipant{Party: domain.PlanPartySeat, Seat: "night", Entry: domain.PlanParticipantPresent})
	plan.Threads[0].Participants = parties
	plan.Threads = append(plan.Threads, everyone)
	return plan
}

func (bench *structureBench) daily(crew int64) int64 {
	bench.t.Helper()
	threads, err := bench.crews.ListStandingThreads(bench.ctx, crew)
	at := slices.IndexFunc(threads, func(thread domain.CrewThreadOrigin) bool { return thread.Key == "daily" })
	if err != nil || at < 0 {
		bench.t.Fatalf("the daily thread of crew %d is not in %+v, %v", crew, threads, err)
	}
	return threads[at].ThreadID
}

func (bench *structureBench) owners(thread int64) int64 {
	return bench.id(`SELECT count(*) FROM thread_participants tp JOIN agents a ON a.id = tp.agent_id WHERE tp.thread_id = $1 AND a.agent_type = 'human' AND a.user_id = $2`, thread, bench.user)
}

func TestWhoIsAddedEntersAKeptThreadPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	owner := domain.PlanParticipant{Party: domain.PlanPartyOwner, Entry: domain.PlanParticipantPresent}
	desk := domain.PlanParticipant{Party: domain.PlanPartySeat, Seat: "desk", Entry: domain.PlanParticipantPresent}
	night := domain.PlanParticipant{Party: domain.PlanPartySeat, Seat: "night", Entry: domain.PlanParticipantPresent}
	crew := bench.install(presentPlan(desk), nil)
	thread := bench.daily(crew)
	stays, leaver, added := bench.declare("aaaaa"), bench.declare("bbbbb"), bench.declare("ccccc")
	bench.hold(crew, "desk", stays)
	bench.hold(crew, "desk", leaver)
	bench.hold(crew, "night", added)
	if _, err := bench.messaging().LeaveThread(ctx, bench.agent(leaver), thread, "done here", true); err != nil {
		t.Fatalf("leave: %v", err)
	}
	bench.present(thread, stays)
	if bench.owners(thread) != 0 {
		t.Error("the owner is there without being in the plan")
	}

	bench.follow(crew, bench.create(presentPlan(desk, night), nil))
	if bench.daily(crew) != thread {
		t.Fatal("the same key opened another thread")
	}
	bench.present(thread, stays, added)
	bench.follow(crew, bench.create(presentPlan(owner, desk, night), nil))
	bench.present(thread, stays, added)
	if bench.owners(thread) != 1 {
		t.Errorf("the owner added is there %d times", bench.owners(thread))
	}
	bench.joinedLines(thread, 4)
}

func TestTheOutsideLeavesAThreadThatBecomesTheOwnersPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	desk := domain.PlanParticipant{Party: domain.PlanPartySeat, Seat: "desk", Entry: domain.PlanParticipantPresent}
	owner := domain.PlanParticipant{Party: domain.PlanPartyOwner, Entry: domain.PlanParticipantPresent}
	plain := presentPlan(desk)
	crew := bench.install(plain, nil)
	thread := bench.daily(crew)
	seated, helper := bench.declare("aaaaa"), bench.declare("bbbbb")
	bench.hold(crew, "desk", seated)
	pgExec(t, ctx, bench.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role) VALUES ($1, $2, $3, 'member')`, thread, bench.claude, helper)

	content := bench.content()
	invite := func(name string) contentapp.CreateGatewayResult {
		t.Helper()
		made, err := content.CreateGateway(ctx, bench.owner(), thread, contentapp.CreateGatewayInput{Name: name})
		if err != nil {
			t.Fatalf("invite %s: %v", name, err)
		}
		return made
	}
	active, waiting := invite("Visitor"), invite("Later")
	if _, err := content.ActivateGateway(ctx, active.Code); err != nil {
		t.Fatalf("let the guest in: %v", err)
	}
	guest := domain.Actor{Kind: domain.ActorGateway, GatewayID: active.Gateway.ID, GatewayThreadID: thread}
	said, _, err := content.PostGatewayMessage(ctx, guest, "Hello", nil)
	if err != nil {
		t.Fatalf("the guest writes: %v", err)
	}
	box := bench.id(`INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box-bob', 'machine') RETURNING id`, bench.stranger)
	foreign := bench.id(`INSERT INTO agents (machine_id, name, agent_type, repo) VALUES ($1, 'codex-bob', 'codex', 'example/repo') RETURNING id`, box)
	visit := bench.id(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at) VALUES ($1, 'zzzzz', 'codex', 'push', $2, $2) RETURNING id`, foreign, bench.now)
	pgExec(t, ctx, bench.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role) VALUES ($1, $2, $3, 'member')`, thread, foreign, visit)
	pending := bench.id(`INSERT INTO pending_invitations (thread_id, agent_id, invited_by_kind, invited_by_label, include_history, reads_from, expires_at) VALUES ($1, $2, 'human', 'alice', true, 0, $3) RETURNING id`,
		thread, foreign, time.Now().Add(time.Hour))

	bench.follow(crew, bench.create(presentPlan(owner, desk), nil))
	bench.present(thread, seated, helper)
	if _, err := content.GetGatewayThread(ctx, guest, 0); err == nil {
		t.Error("the guest still reads")
	}
	if _, _, err := content.PostGatewayMessage(ctx, guest, "Still here", nil); err == nil {
		t.Error("the guest still writes")
	}
	if _, err := content.ActivateGateway(ctx, waiting.Code); err == nil {
		t.Error("the code of a guest still works")
	}
	outside := domain.Actor{Kind: domain.ActorSession, UserID: bench.stranger, AgentID: foreign, SessionID: visit}
	if _, err := bench.messaging().GetThread(ctx, outside, thread); err == nil {
		t.Error("the agent of another account still reads")
	}
	if _, err := bench.messaging().JoinThread(ctx, outside, thread, "to come back"); err == nil {
		t.Error("the agent of another account comes back")
	}
	if left := bench.id(`SELECT count(*) FROM thread_participants tp JOIN agents a ON a.id = tp.agent_id WHERE tp.thread_id = $1 AND (a.id = $2 OR a.agent_type = 'guest')`, thread, foreign); left != 0 {
		t.Errorf("%d from outside are still there", left)
	}
	if kept := bench.id(`SELECT count(*) FROM pending_invitations WHERE id = $1 AND state = 'cancelled' AND resolved_at IS NOT NULL`, pending); kept != 1 {
		t.Error("the invitation still waits")
	}
	if kept := bench.id(`SELECT count(*) FROM messages WHERE id = $1 AND deleted_at IS NULL`, said); kept != 1 {
		t.Error("the message of the guest is gone")
	}
	if exits := bench.id(`SELECT count(*) FROM messages WHERE thread_id = $1 AND event = 'removed'`, thread); exits != 3 {
		t.Errorf("%d exits are announced, want three", exits)
	}

	bench.follow(crew, bench.create(plain, nil))
	bench.present(thread, seated, helper)
	gateways, err := content.ListGateways(ctx, bench.owner(), thread)
	if err != nil || len(gateways) != 2 || slices.ContainsFunc(gateways, func(gateway domain.GatewayRecord) bool { return gateway.RevokedAt == nil }) {
		t.Errorf("once the owner is withdrawn: %+v, %v", gateways, err)
	}
}

func (bench *structureBench) wokenByAll(thread, session int64, want bool) {
	bench.t.Helper()
	if got := bench.id(`SELECT count(*) FROM thread_participants WHERE thread_id = $1 AND session_id = $2 AND woken_by_all = $3`, thread, session, want); got != 1 {
		bench.t.Errorf("session %d in thread %d: %d participations woken by all = %v, want one", session, thread, got, want)
	}
}

func TestTheFollowedVersionSaysWhatWakesASeatInItsStandingThreadsPG(t *testing.T) {
	_, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	desk := domain.PlanParticipant{Party: domain.PlanPartySeat, Seat: "desk", Entry: domain.PlanParticipantPresent}
	woken := desk
	woken.WokenByAll = true
	crew := bench.install(presentPlan(desk), nil)
	thread, session := bench.daily(crew), bench.declare("aaaaa")
	bench.hold(crew, "desk", session)
	bench.wokenByAll(thread, session, false)
	if elsewhere := bench.id(`SELECT count(*) FROM thread_participants WHERE session_id = $1 AND thread_id <> $2 AND woken_by_all`, session, thread); elsewhere != 1 {
		t.Errorf("woken by everything in %d other threads, want one", elsewhere)
	}

	bench.follow(crew, bench.create(presentPlan(woken), nil))
	bench.wokenByAll(thread, session, true)
	bench.follow(crew, bench.create(presentPlan(desk), nil))
	bench.wokenByAll(thread, session, false)
	heir := bench.declare("bbbbb")
	bench.handOver(session, heir)
	bench.wokenByAll(thread, heir, false)
}
