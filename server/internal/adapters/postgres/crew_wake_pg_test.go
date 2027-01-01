package postgres_test

import (
	"slices"
	"testing"
	"time"

	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
)

func (bench *structureBench) wokenByAll(moment string, thread, session int64, want bool) {
	bench.t.Helper()
	if got := bench.id(`SELECT count(*) FROM thread_participants WHERE thread_id = $1 AND session_id = $2 AND woken_by_all = $3`, thread, session, want); got != 1 {
		bench.t.Errorf("%s: session %d has %d participations in thread %d woken by every message = %v, want one", moment, session, got, thread, want)
	}
}

func planWaking(reader, otherAgents bool) domain.StructurePlan {
	plan := reviewPlan()
	settle := func(thread *domain.PlanThread) {
		thread.Participants = append(slices.Clone(thread.Participants), domain.PlanParticipant{
			Party: domain.PlanPartyOwnerAgents, Entry: domain.PlanParticipantMayEnter, WokenByAll: otherAgents,
		})
		for index := range thread.Participants {
			if thread.Participants[index].Seat == "reader" {
				thread.Participants[index].WokenByAll = reader
			}
		}
	}
	settle(&plan.Threads[0])
	for index := range plan.Templates {
		settle(&plan.Templates[index])
	}
	return plan
}

func (bench *reviewBench) followPlan(plan domain.StructurePlan) {
	bench.t.Helper()
	bench.follow(bench.crew, bench.create(plan, map[domain.PlanDocumentKey]int64{"rules": bench.rules}))
}

func (bench *reviewBench) openWith(address string) int64 {
	bench.t.Helper()
	opened, err := bench.templates().CreateThread(bench.ctx, bench.agent(bench.desk), messagingapp.CreateThreadInput{
		Subject: "Review the till", Template: "plain", Participants: []string{"web-claude@laptop#ddddd", address},
	})
	if err != nil {
		bench.t.Fatalf("open with %s: %v", address, err)
	}
	return opened.ID
}

func TestEveryEntryInAThreadOfTheCrewTakesItsSettingPG(t *testing.T) {
	ctx, bench := newReviewBench(t)
	helper, launched := bench.declare("fffff"), bench.declare("ggggg")
	bench.followPlan(planWaking(false, false))
	opened := bench.openWith("web-claude@laptop#fffff")
	bench.wokenByAll("the opener", opened, bench.desk, true)
	bench.wokenByAll("a named seat", opened, bench.freeReader, false)
	bench.wokenByAll("a named agent without a seat", opened, helper, false)

	joined, invited := bench.openFrom("incident"), bench.openFrom("incident")
	if _, err := bench.templates().JoinThread(ctx, bench.agent(bench.freeReader), joined, "to help"); err != nil {
		t.Fatalf("join: %v", err)
	}
	bench.wokenByAll("a seat that joins", joined, bench.freeReader, false)
	if _, err := bench.templates().InviteParticipant(ctx, bench.agent(bench.desk), messagingapp.InviteParticipantInput{ThreadID: invited, AgentRef: "web-claude@laptop#ddddd", Reason: "to help"}); err != nil {
		t.Fatalf("invite: %v", err)
	}
	bench.wokenByAll("an invited seat", invited, bench.freeReader, false)

	for name, thread := range map[string]int64{"a template": opened, "a standing thread": bench.standing(bench.crew)} {
		if _, _, err := bench.launches().AutoJoinSpawnedSession(ctx, thread, bench.claude, launched, nil, 0, "joined", []byte(`{}`), bench.now); err != nil {
			t.Fatalf("launch in %s: %v", name, err)
		}
		bench.wokenByAll("a session launched in "+name, thread, launched, false)
		bench.id(`INSERT INTO pending_invitations (thread_id, agent_id, invited_by_kind, invited_by_label, include_history, reads_from, expires_at) VALUES ($1, $2, 'human', 'alice', true, 0, $3) RETURNING id`,
			thread, bench.elsewhere, bench.now.Add(time.Hour))
	}
	arrived := bench.session(bench.elsewhere, "", nil)
	if accepted, err := bench.sessionRepo().AcceptPendingInvitations(ctx, bench.elsewhere, arrived, nil, bench.now); err != nil || accepted != 2 {
		t.Fatalf("accept the waiting invitations: %d, %v", accepted, err)
	}
	bench.wokenByAll("an invitation accepted on arrival", opened, arrived, false)
	bench.wokenByAll("an invitation accepted on arrival", bench.standing(bench.crew), arrived, false)
}

func TestAChangeOfTheCrewChangesWhatWakesThosePresentPG(t *testing.T) {
	ctx, bench := newReviewBench(t)
	helper := bench.declare("fffff")
	thread := bench.openWith("web-claude@laptop#fffff")
	everyone := func(moment string, desk, reader, other bool) {
		t.Helper()
		bench.wokenByAll(moment+", the desk", thread, bench.desk, desk)
		bench.wokenByAll(moment+", the reader", thread, bench.freeReader, reader)
		bench.wokenByAll(moment+", the other agent", thread, helper, other)
	}
	everyone("at the opening", true, true, true)
	bench.followPlan(planWaking(false, true))
	everyone("with a quiet seat", true, false, true)
	standing := bench.standing(bench.crew)
	bench.wokenByAll("in the standing thread", standing, bench.freeReader, false)
	hold := bench.id(`SELECT h.id FROM seat_holds h JOIN sessions s ON s.lineage_id = h.lineage_id WHERE s.id = $1 AND h.ended_at IS NULL`, bench.freeReader)
	if err := bench.crews.EndSeatHold(ctx, bench.user, hold, domain.SeatHoldFreedByOwner, bench.now); err != nil {
		t.Fatalf("free the seat: %v", err)
	}
	everyone("once the reader left its seat", true, true, true)
	bench.wokenByAll("in the standing thread, without a seat", standing, bench.freeReader, true)
	bench.followPlan(planWaking(true, false))
	everyone("with quiet agents", true, false, false)
	dropped := planWaking(true, false)
	dropped.Templates = []domain.PlanThread{dropped.Templates[0], dropped.Templates[2]}
	dropped.Seats[0].OpensThreads.Templates = []domain.SeatThreadTemplate{{Template: "review"}, {Template: "incident"}}
	bench.followPlan(dropped)
	everyone("once the template left the plan", true, true, true)
	bench.followPlan(planWaking(true, false))
	everyone("once the template is back", true, false, false)
	bench.remove(bench.crew)
	everyone("once the crew is removed", true, true, true)
	bench.wokenByAll("in the standing thread of a removed crew", standing, bench.freeReader, true)
}

func TestAStandingThreadOutOfThePlanWakesEveryoneAgainPG(t *testing.T) {
	_, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	quiet := presentPlan(domain.PlanParticipant{Party: domain.PlanPartySeat, Seat: "desk", Entry: domain.PlanParticipantPresent})
	crew := bench.install(quiet, nil)
	thread, session := bench.daily(crew), bench.declare("aaaaa")
	bench.hold(crew, "desk", session)
	bench.wokenByAll("a seat that is taken", thread, session, false)
	heir := bench.declare("bbbbb")
	bench.handOver(session, heir)
	bench.wokenByAll("its relay", thread, heir, false)
	without := quiet
	without.Threads = quiet.Threads[1:]
	bench.follow(crew, bench.create(without, nil))
	bench.wokenByAll("out of the plan", thread, heir, true)
}
