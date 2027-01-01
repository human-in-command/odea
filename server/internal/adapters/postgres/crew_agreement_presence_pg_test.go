package postgres_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	structuresapp "odea/server/internal/app/structures"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestTheOneWhoAskedIsFoundWhileAsleepPG(t *testing.T) {
	ctx, bench := newObservingBench(t)
	asker, gone := bench.declare("aaaaa"), bench.declare("bbbbb")
	isPresent := func(session int64) bool {
		t.Helper()
		_, found, err := bench.crews.ReadRelayActor(ctx, session)
		if err != nil {
			t.Fatalf("read the one who asked: %v", err)
		}
		return found
	}
	handoff := bench.pending(asker, domain.HandoffStateHibernated)
	bench.close(asker, apiv3.SessionEndHibernated)
	bench.close(gone, apiv3.SessionEndStopRequested)
	if !isPresent(asker) || isPresent(gone) {
		t.Errorf("asleep: %v, ended: %v", isPresent(asker), isPresent(gone))
	}
	for _, session := range []int64{asker, gone} {
		if err := bench.crews.TellRelay(ctx, session, "Agreement 1 is done.", bench.now); err != nil {
			t.Fatalf("tell session %d: %v", session, err)
		}
	}
	bench.told(gone, 0)

	woken := bench.declare("ccccc")
	pgExec(t, ctx, bench.pool, `UPDATE handoffs SET state = 'launch', due_at = $2 WHERE id = $1`, handoff, bench.now.Add(time.Hour))
	if !isPresent(asker) {
		t.Error("the one who asked is lost while it wakes")
	}
	bench.attach(handoff, asker, woken)
	bench.told(woken, 1)

	pgExec(t, ctx, bench.pool, `UPDATE users SET state = 'suspended' WHERE id = $1`, bench.user)
	if isPresent(asker) {
		t.Error("a suspended account still makes its gesture")
	}
}

func TestASleeperDoesNotAnswerAndATargetHasItsAddressPG(t *testing.T) {
	ctx, bench := newObservingBench(t)
	lead, desk := bench.declare("aaaaa"), bench.declare("bbbbb")
	crew := bench.team()
	bench.hold(crew, lead, "lead")
	bench.hold(crew, desk, "desk")
	canAnswer := func() bool {
		t.Helper()
		work, _, err := bench.repo.ReadCrewWork(ctx, crew, domain.AskedGesture{})
		if err != nil {
			t.Fatalf("read the crew: %v", err)
		}
		return slices.ContainsFunc(work.Situation.Sessions, func(session domain.CrewSession) bool {
			return session.Seat == "lead" && session.CanAnswer
		})
	}
	if !canAnswer() {
		t.Error("the lead is awake and cannot answer")
	}
	asked := bench.ask(domain.StructureGestureEnterThread, 0, desk)
	asked.Targets = []domain.RecordedActor{bench.actor(lead)}
	around, err := bench.repo.ReadGestureSurroundings(ctx, asked)
	if err != nil || !slices.ContainsFunc(around.Asked, func(actor domain.GestureActor) bool {
		return actor.Asked.Session == lead && strings.HasSuffix(actor.Address, "@laptop#aaaaa")
	}) {
		t.Errorf("who is touched = %+v, %v", around.Asked, err)
	}
	asked.Thread = bench.thread("One task", desk, desk, lead)
	around, err = bench.repo.ReadGestureSurroundings(ctx, asked)
	if err != nil || len(around.Present) != 2 || slices.ContainsFunc(around.Present, func(actor domain.GestureActor) bool { return actor.Address == "" || actor.Account != bench.user }) {
		t.Errorf("who is present = %+v, %v", around.Present, err)
	}
	bench.pending(lead, domain.HandoffStateHibernated)
	bench.close(lead, apiv3.SessionEndHibernated)
	if canAnswer() {
		t.Error("the lead sleeps and is still asked")
	}
}

func TestRemovingACrewDropsItsAgreementsPG(t *testing.T) {
	ctx, bench := newObservingBench(t)
	lead, desk := bench.declare("aaaaa"), bench.declare("bbbbb")
	crew := bench.team()
	bench.hold(crew, lead, "lead")
	bench.hold(crew, desk, "desk")
	thread := bench.thread("One task", desk, desk)
	waiting := bench.keep(crew, thread, desk, domain.CrewMember{Party: domain.PlanPartySeat, Seat: "lead"})
	count := `SELECT count(*) FROM breadcrumbs WHERE to_session = $1`
	if before := bench.id(count, desk); before != 0 {
		t.Fatalf("told %d times before", before)
	}
	if _, err := bench.structureBench.service().Remove(ctx, bench.owner(), crew, structuresapp.Decision{Reason: "Closed", IsAppliedNow: true}); err != nil {
		t.Fatalf("remove: %v", err)
	}
	kept, err := bench.crews.FindAgreement(ctx, waiting.ID)
	if err != nil || kept.State != domain.CrewAgreementNotMade || kept.Request != "" || !strings.Contains(kept.AnswerReason, "removed") {
		t.Errorf("kept = %+v, %v", kept, err)
	}
	if told := bench.id(count, desk); told != 2 {
		t.Errorf("the one who asked was told %d times, want the removal and its agreement", told)
	}
	if left, err := bench.crews.ListPendingOwnerAgreements(ctx, bench.user); err != nil || len(left) != 0 {
		t.Errorf("%d agreements still wait, %v", len(left), err)
	}
}
