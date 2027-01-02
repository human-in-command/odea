package postgres_test

import (
	"context"
	"testing"

	messagingapp "odea/server/internal/app/messaging"
	structuresapp "odea/server/internal/app/structures"
	"odea/server/internal/domain"
)

func (links *linkBench) validate(number int, plan domain.StructurePlan) {
	links.t.Helper()
	draft := structuresapp.Draft{Name: "Support", Purpose: "Answers customers", Plan: plan, Reason: "Shorter"}
	if _, err := links.service().Save(links.ctx, links.owner(), links.structure, number-1, draft, true); err != nil {
		links.t.Fatalf("save version %d: %v", number, err)
	}
	if _, err := links.service().Validate(links.ctx, links.owner(), links.structure, number, 0, structuresapp.Decision{IsAppliedNow: true}); err != nil {
		links.t.Fatalf("validate version %d: %v", number, err)
	}
}

func withoutDaily() domain.StructurePlan {
	plan := presentPlan(ownerThere, deskThere)
	plan.Threads = plan.Threads[1:]
	return plan
}

func newLeftBench(t *testing.T) (context.Context, *linkBench, int64, int64) {
	t.Helper()
	ctx, links := newLinkBench(t, ownerThere, deskThere)
	desk, night := links.declare("aaaaa"), links.declare("bbbbb")
	links.hold(links.crew, "desk", desk)
	links.hold(links.crew, "night", night)
	links.link()
	links.validate(2, withoutDaily())
	return ctx, links, desk, night
}

func (links *linkBench) guarded(moment string, session int64) {
	links.t.Helper()
	entry, _, err := links.messages().FindPlanThreadEntry(links.ctx, links.thread, session)
	if err != nil || !entry.Approval.IsLinked || entry.Approval.CheckAccess(domain.ThreadAccessFree) == nil {
		links.t.Errorf("%s: the past of the thread is no longer guarded: %+v, %v", moment, entry.Approval, err)
	}
}

func (links *linkBench) approvedSeats(moment string, want int64) {
	links.t.Helper()
	if got := links.id(`SELECT count(*) FROM crew_thread_readers WHERE thread_id = $1 AND party = 'seat'`, links.thread); got != want {
		links.t.Errorf("%s: %d seats are approved, want %d", moment, got, want)
	}
}

func TestALinkedThreadThatLeavesThePlanStaysOpenAndKeepsItsPastPG(t *testing.T) {
	ctx, links, desk, night := newLeftBench(t)
	if left, err := links.messages().GetThread(ctx, links.thread); err != nil || left.State != domain.ThreadStateOpen {
		t.Errorf("the thread that left the plan = %+v, %v", left, err)
	}
	if origin, found, err := links.crews.FindCrewThread(ctx, links.thread); err != nil || found {
		t.Errorf("the plan still holds the thread: %+v, %v", origin, err)
	}
	links.reads("an approved seat already there", desk, links.past, true)
	links.reads("an unapproved seat", night, links.past, false)
	links.guarded("once left", night)
	brief := links.say(links.thread, "Ship the orders")
	launched := links.attachLaunch(links.crew, &links.thread, brief, "ccccc")
	links.reads("launched into the thread", launched, links.past, false)

	byAgent, byOwner := links.declare("ddddd"), links.declare("eeeee")
	links.invite(links.agent(desk), "web-claude@laptop#ddddd")
	links.reads("invited by an agent", byAgent, links.past, false)
	links.invite(links.owner(), "web-claude@laptop#eeeee")
	links.reads("invited by the owner", byOwner, links.past, true)

	if _, err := links.messaging().CloseThread(ctx, links.owner(), messagingapp.CloseThreadInput{ThreadID: links.thread, Conclusion: "Done", Confirm: true}); err != nil {
		t.Fatalf("close: %v", err)
	}
	if _, err := links.messaging().ReopenThread(ctx, links.owner(), messagingapp.ReopenThreadInput{ThreadID: links.thread, Reason: "More"}); err != nil {
		t.Fatalf("reopen: %v", err)
	}
	links.reads("closed and reopened", night, links.past, false)
	links.guarded("closed and reopened", night)
}

func TestAReliefDoesNotOpenThePastOfAThreadThatLeftThePlanPG(t *testing.T) {
	ctx, links := newLinkBench(t, ownerThere, deskThere)
	first, next := links.declare("aaaaa"), links.declare("bbbbb")
	links.hold(links.crew, "night", first)
	links.link()
	links.validate(2, withoutDaily())
	pending := links.reliefOf(first)
	pgExec(t, ctx, links.pool, `DELETE FROM thread_participants WHERE thread_id = $1 AND session_id = $2`, links.thread, first)
	links.attach(pending, first, next)
	links.reads("the relief of an unapproved seat", next, links.past, false)
}

func TestTheApprovalOfAThreadThatLeftDoesNotPassToAnotherSeatPG(t *testing.T) {
	_, links, _, _ := newLeftBench(t)
	links.approvedSeats("once left", 1)
	withoutDesk := withoutDaily()
	withoutDesk.Seats = withoutDesk.Seats[1:]
	withoutDesk.Seats[0].Above = ""
	withoutDesk.Threads = nil
	links.validate(3, withoutDesk)
	links.approvedSeats("the seat is gone", 0)
}

func TestAnotherStructureEmptiesTheApprovalOfAThreadThatLeftPG(t *testing.T) {
	_, links, _, _ := newLeftBench(t)
	links.follow(links.crew, links.create(withoutDaily(), nil))
	links.approvedSeats("another structure", 0)
	links.guarded("another structure", links.declare("fffff"))
}

func TestDissolvingTheCrewEndsTheGuardOfALeftThreadPG(t *testing.T) {
	_, links, _, night := newLeftBench(t)
	links.remove(links.crew)
	entry, _, err := links.messages().FindPlanThreadEntry(links.ctx, links.thread, night)
	if err != nil || entry.Approval.IsLinked {
		t.Errorf("a dissolved crew still guards the thread: %+v, %v", entry.Approval, err)
	}
}
