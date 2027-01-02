package postgres_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	messagingapp "odea/server/internal/app/messaging"
	structuresapp "odea/server/internal/app/structures"
	"odea/server/internal/domain"
)

func (links *linkBench) validate(number, known int, plan domain.StructurePlan) {
	links.t.Helper()
	draft := structuresapp.Draft{Name: "Support", Purpose: "Answers customers", Plan: plan, Reason: "Shorter"}
	if _, err := links.service().Save(links.ctx, links.owner(), links.structure, number-1, draft, true); err != nil {
		links.t.Fatalf("save version %d: %v", number, err)
	}
	if _, err := links.service().Validate(links.ctx, links.owner(), links.structure, number, known, structuresapp.Decision{IsAppliedNow: true}); err != nil {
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
	links.validate(2, 0, withoutDaily())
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

func (links *linkBench) freeRefused(moment string) {
	links.t.Helper()
	if _, err := links.messaging().SetThreadAccessFromInterface(links.ctx, links.owner(), links.thread, "free"); !errors.Is(err, domain.ErrConflict) {
		links.t.Errorf("%s: a free access gives %v, want a refusal", moment, err)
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
	links.guarded("once left", night)
	links.freeRefused("once left")

	links.invite(links.agent(desk), "web-claude@laptop#bbbbb")
	links.reads("an unapproved seat invited by an agent", night, links.say(links.thread, "Since then"), true)
	links.reads("an unapproved seat invited by an agent", night, links.past, false)

	byOwner := links.declare("eeeee")
	links.invite(links.owner(), "web-claude@laptop#eeeee")
	links.reads("invited by the owner", byOwner, links.past, true)
}

func TestALaunchIntoAThreadThatLeftThePlanReadsFromItsBriefPG(t *testing.T) {
	_, links := newLinkBench(t, ownerThere, nightThere)
	links.link()
	links.validate(2, 0, withoutDaily())
	brief := links.say(links.thread, "Ship the orders")
	launched := links.attachLaunch(links.crew, &links.thread, brief, "aaaaa")
	links.reads("launched in an unapproved seat", launched, brief, true)
	links.reads("launched in an unapproved seat", launched, links.past, false)
}

func TestAThreadClosedWithoutItsApprovalsStaysGuardedOnceReopenedPG(t *testing.T) {
	ctx, links, desk, night := newLeftBench(t)
	pgExec(t, ctx, links.pool, `DELETE FROM crew_thread_readers WHERE thread_id = $1`, links.thread)
	if _, err := links.messaging().CloseThread(ctx, links.owner(), messagingapp.CloseThreadInput{ThreadID: links.thread, Conclusion: "Done", Confirm: true}); err != nil {
		t.Fatalf("close: %v", err)
	}
	if _, err := links.messaging().ReopenThread(ctx, links.owner(), messagingapp.ReopenThreadInput{ThreadID: links.thread, Reason: "More"}); err != nil {
		t.Fatalf("reopen: %v", err)
	}
	links.guarded("closed and reopened", night)
	links.freeRefused("closed and reopened")
	links.invite(links.agent(desk), "web-claude@laptop#bbbbb")
	links.reads("closed and reopened", night, links.say(links.thread, "Since then"), true)
	links.reads("closed and reopened", night, links.past, false)
}

func TestAReliefDoesNotOpenThePastOfAThreadThatLeftThePlanPG(t *testing.T) {
	ctx, links := newLinkBench(t, ownerThere, deskThere)
	first, refused, next := links.declare("aaaaa"), links.declare("bbbbb"), links.declare("ccccc")
	links.hold(links.crew, "night", first)
	links.link()
	links.addNightDesk()
	links.validate(3, 2, withoutDaily())
	links.attach(links.reliefOf(first), first, refused)
	pending := links.reliefOf(refused)
	pgExec(t, ctx, links.pool, `DELETE FROM thread_participants WHERE thread_id = $1 AND session_id = $2`, links.thread, refused)
	links.attach(pending, refused, next)
	links.present(links.thread, next)
	links.reads("after two reliefs", next, links.say(links.thread, "Since then"), true)
	links.reads("after two reliefs", next, links.past, false)
}

func TestTheApprovalOfAThreadThatLeftDoesNotPassToAnotherSeatPG(t *testing.T) {
	_, links, _, _ := newLeftBench(t)
	links.approvedSeats("once left", 1)
	withoutDesk := withoutDaily()
	withoutDesk.Seats = withoutDesk.Seats[1:]
	withoutDesk.Seats[0].Above = ""
	withoutDesk.Threads[0].Participants = []domain.PlanParticipant{ownerThere, nightThere}
	links.validate(3, 2, withoutDesk)
	links.approvedSeats("the seat is gone", 0)
}

func TestOneChangeThatMovesAndDropsTheThreadEndsItsApprovalsPG(t *testing.T) {
	_, links := newLinkBench(t, ownerThere, deskThere)
	links.link()
	links.follow(links.crew, links.create(withoutDaily(), nil))
	links.approvedSeats("one change", 0)
}

func TestARequestFromBeforeTheLinkStillClimbsToAnApprovedSeatPG(t *testing.T) {
	ctx, links := newLinkBench(t, ownerThere, deskThere)
	asked := links.declare("aaaaa")
	links.join(asked, time.Now().Add(-time.Minute))
	links.hold(links.crew, "night", asked)
	early := links.request(asked)
	pgExec(t, ctx, links.pool, `UPDATE messages SET created_at = $2 WHERE id = $1`, early, time.Now().Add(-time.Minute))
	links.link()
	links.validate(2, 0, withoutDaily())
	awaited, err := links.crews.ListAwaitedRequests(ctx, links.crew)
	if err != nil || len(awaited) != 1 || !slices.Contains(awaited[0].Past.ApprovedSeats, domain.SeatKey("desk")) {
		t.Errorf("awaited = %+v, %v", awaited, err)
	}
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
	if rows := links.id(`SELECT count(*) FROM crew_thread_readers WHERE thread_id = $1`, links.thread); rows != 0 {
		t.Errorf("a dissolved crew still keeps %d approved readers", rows)
	}
	entry, _, err := links.messages().FindPlanThreadEntry(links.ctx, links.thread, night)
	if err != nil || entry.Approval.IsLinked {
		t.Errorf("a dissolved crew still guards the thread: %+v, %v", entry.Approval, err)
	}
}
