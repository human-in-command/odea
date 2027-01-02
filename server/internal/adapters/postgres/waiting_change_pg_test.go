package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	structuresapp "odea/server/internal/app/structures"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type stoppedSessions struct{ ids []int64 }

func (stopped *stoppedSessions) StopSeatSession(_ context.Context, session domain.StoppingSession) error {
	stopped.ids = append(stopped.ids, session.SessionID)
	return nil
}

func ledPlan(withDesk bool) domain.StructurePlan {
	plan := supportPlan("")
	lead := plan.Seats[0]
	lead.Key, lead.Name = "lead", "Lead"
	desk := plan.Seats[0]
	desk.Above = "lead"
	member := domain.PlanParticipant{Party: domain.PlanPartySeat, Seat: "lead", Entry: domain.PlanParticipantPresent, WokenByAll: true}
	plan.Threads[0].Documents = nil
	if withDesk {
		plan.Seats = []domain.Seat{lead, desk}
		plan.Threads[0].Participants = append(plan.Threads[0].Participants, member)
		return plan
	}
	plan.Seats, plan.Threads[0].Name = []domain.Seat{lead}, "Day of {name}"
	plan.Threads[0].Participants = []domain.PlanParticipant{plan.Threads[0].Participants[0], member}
	return plan
}

func (bench *structureBench) waits(crew int64, want bool) *domain.WaitingCrewChange {
	bench.t.Helper()
	waiting, err := bench.crews.GetWaitingChange(bench.ctx, crew)
	if err != nil || (waiting != nil) != want {
		bench.t.Fatalf("what waits in crew %d = %+v, %v, want %t", crew, waiting, err, want)
	}
	return waiting
}

func TestARemovedSeatIsAwaitedThenStoppedPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	service, stopped := bench.service(), &stoppedSessions{}
	service.SetSessionStopper(stopped)
	crew := bench.install(ledPlan(true), nil)
	standing := bench.standing(crew)
	lead, first, second, heir := bench.declare("aaaaa"), bench.declare("bbbbb"), bench.declare("ccccc"), bench.declare("ddddd")
	bench.hold(crew, "lead", lead)
	place := bench.hold(crew, "desk", first)
	bench.hold(crew, "desk", second)

	side := bench.id(`INSERT INTO threads (subject, created_by, scope, owner_user_id) VALUES ('Invoice', $1, 'personal', $2) RETURNING id`, bench.claude, bench.user)
	pgExec(t, ctx, bench.pool, `INSERT INTO crew_threads (thread_id, crew_id, structure_id, version_number, plan_object, plan_key, opened_by_seat)
		SELECT $1, id, structure_id, version_number, 'template', 'invoice', 'desk' FROM crews WHERE id = $2`, side, crew)
	request := bench.id(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, for_agent, for_session, content) VALUES ($1, $2, 'request', $3, $4, $5, 'please') RETURNING id`,
		side, bench.user, bench.gemini, bench.claude, first)
	bench.id(`INSERT INTO request_statuses (message_id, agent_id, session_id) VALUES ($1, $2, $3) RETURNING id`, request, bench.claude, first)

	next := bench.create(ledPlan(false), nil)
	shown, err := service.Replace(ctx, bench.owner(), crew, next, 1, structuresapp.Decision{Reason: "Quiet season"})
	if err != nil || len(shown.Crews) != 1 || shown.Crews[0].Waiting == nil || shown.Crews[0].StructureID == next {
		t.Fatalf("replace = %+v, %v", shown.Crews, err)
	}
	bench.told(first, 1)
	if waiting := bench.waits(crew, true); len(waiting.Asked) != 3 || waiting.OwnerUserID != bench.user || waiting.StructureID != next {
		t.Errorf("waiting = %+v", waiting)
	}

	var refusal *domain.Refusal
	if _, err := service.ReadyForAgent(ctx, bench.agent(first), crew, "", false); !errors.As(err, &refusal) || refusal.Code != apiv3.CodeConfirmationRequired {
		t.Errorf("ready with work left: %v", err)
	}
	if _, err := service.ReadyForAgent(ctx, bench.agent(first), crew, "", true); err != nil {
		t.Fatalf("the first session is ready: %v", err)
	}
	bench.handOver(second, heir)
	if _, err := service.ReadyForAgent(ctx, bench.agent(heir), crew, "", false); !errors.As(err, &refusal) || refusal.Code != apiv3.CodeConfirmationRequired {
		t.Errorf("ready with a thread of the seat left open: %v", err)
	}
	if _, err := service.ReadyForAgent(ctx, bench.agent(heir), crew, "", true); err != nil {
		t.Fatalf("the successor of the second session is ready: %v", err)
	}
	bench.waits(crew, true)
	if _, err := service.ReadyForAgent(ctx, bench.agent(lead), crew, "", false); err != nil {
		t.Fatalf("the seat above is ready: %v", err)
	}
	bench.waits(crew, false)
	if moved, err := bench.crews.GetCrew(ctx, bench.user, crew); err != nil || moved.StructureID != next {
		t.Errorf("crew = %+v, %v", moved, err)
	}

	if passed := bench.id(`SELECT count(*) FROM request_statuses rs JOIN messages m ON m.id = rs.message_id WHERE m.id = $1 AND rs.session_id = $2 AND m.for_session = $2 AND rs.closed_at IS NULL`, request, lead); passed != 1 {
		t.Error("the open request did not go to the seat above")
	}
	if reads := bench.id(`SELECT reads_from FROM thread_participants WHERE thread_id = $1 AND session_id = $2`, side, lead); reads != request {
		t.Errorf("the seat above reads the thread from %d, want %d", reads, request)
	}
	bench.received(lead, side, request-1)
	if again := bench.standing(crew); again != standing {
		t.Errorf("the standing thread became %d, want %d", again, standing)
	}
	if kept, err := bench.messages().GetThread(ctx, standing); err != nil || kept.Subject != "Day of Shop" || kept.State != domain.ThreadStateOpen || kept.Goal != "Follow the work of Shop" {
		t.Errorf("the standing thread = %+v, %v", kept, err)
	}
	if lines := bench.id(`SELECT count(*) FROM messages WHERE thread_id = $1 AND event = 'renamed'`, standing); lines != 1 {
		t.Errorf("the new name is announced %d times", lines)
	}

	bench.open(crew, lead, first, heir)
	if moved, err := service.RunWaitingChanges(ctx); err != nil || moved != 2 || len(stopped.ids) != 2 {
		t.Errorf("stopped = %v, %d, %v", stopped.ids, moved, err)
	}
	bench.close(first, apiv3.SessionEndStopRequested)
	bench.ended(crew, place, domain.SeatHoldStopped)
}

func TestASecondChangeKeepsWhatWasSaidPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	service := bench.service()
	crew := bench.install(ledPlan(true), nil)
	home, err := bench.crews.GetCrew(ctx, bench.user, crew)
	if err != nil {
		t.Fatalf("read the crew: %v", err)
	}
	first, second := bench.declare("bbbbb"), bench.declare("ccccc")
	bench.hold(crew, "desk", first)
	bench.hold(crew, "desk", second)
	if _, err := service.Replace(ctx, bench.owner(), crew, bench.create(ledPlan(false), nil), 1, structuresapp.Decision{}); err != nil {
		t.Fatalf("replace: %v", err)
	}
	if _, err := service.ReadyForAgent(ctx, bench.agent(first), crew, "", false); err != nil {
		t.Fatalf("ready: %v", err)
	}
	former := bench.waits(crew, true)
	other := bench.create(ledPlan(false), nil)
	if _, err := service.Replace(ctx, bench.owner(), crew, other, 1, structuresapp.Decision{}); err != nil {
		t.Fatalf("replace again: %v", err)
	}
	ready := 0
	latest := bench.waits(crew, true)
	for _, asked := range latest.Asked {
		if asked.ReadyAt != nil {
			ready++
		}
	}
	if latest.ChangeID == former.ChangeID || latest.StructureID != other || len(latest.Asked) != 2 || ready != 1 {
		t.Errorf("waiting = %+v", latest)
	}
	if every, err := bench.crews.ListWaitingChanges(ctx); err != nil || len(every) != 1 || every[0].ChangeID != latest.ChangeID {
		t.Errorf("every crew that waits = %+v, %v", every, err)
	}
	if crews, err := bench.crews.LockStructureCrews(ctx, bench.user, other); err != nil || len(crews) != 1 || crews[0].ID != crew {
		t.Errorf("the crews that head to the structure = %+v, %v", crews, err)
	}
	if crews, err := bench.crews.ListCrewsHeadingTo(ctx, bench.user, home.StructureID); err != nil || len(crews) != 0 || latest.DecidedBy != nil {
		t.Errorf("the crews that stay in the former structure = %+v, %v, decided by %v", crews, err, latest.DecidedBy)
	}
	history, err := bench.crews.ListStructureChanges(ctx, bench.user, home.StructureID)
	if err != nil || len(history) != 3 {
		t.Fatalf("history = %+v, %v", history, err)
	}
	for index, want := range []domain.CrewChangeState{domain.CrewChangeWaiting, domain.CrewChangeReplaced, domain.CrewChangeApplied} {
		if touched := history[index].Crews[0]; touched.State != want || (touched.SettledAt == nil) != (want == domain.CrewChangeWaiting) {
			t.Errorf("history %d = %+v, want %s", index, touched, want)
		}
	}
	if _, err := service.Replace(ctx, bench.owner(), crew, home.StructureID, 1, structuresapp.Decision{}); err != nil {
		t.Fatalf("back to what it follows: %v", err)
	}
	bench.waits(crew, false)
	bench.open(crew, first, second)
}

func TestTheWorkerSeesTheLastAwaitedSessionGoPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	service := bench.service()
	crew := bench.install(ledPlan(true), nil)
	standing, seated := bench.standing(crew), bench.declare("bbbbb")
	bench.hold(crew, "desk", seated)
	apart := ledPlan(true)
	apart.Threads[0].Participants = []domain.PlanParticipant{apart.Threads[0].Participants[0], apart.Threads[0].Participants[2]}
	together := ledPlan(true).Threads[0]
	together.Key, together.Name = "together", "Together"
	apart.Threads = append(apart.Threads, together)
	next := bench.create(apart, nil)
	if _, err := service.Replace(ctx, bench.owner(), crew, next, 1, structuresapp.Decision{}); err != nil {
		t.Fatalf("replace: %v", err)
	}
	if moved, err := service.RunWaitingChanges(ctx); err != nil || moved != 0 {
		t.Errorf("nothing changed = %d, %v", moved, err)
	}
	if _, err := service.ApplyWaiting(ctx, bench.owner(), crew); err != nil {
		t.Fatalf("apply: %v", err)
	}
	bench.present(standing)
	if exits := bench.id(`SELECT count(*) FROM messages WHERE thread_id = $1 AND event = 'removed'`, standing); exits != 1 {
		t.Errorf("%d exits are announced, want one", exits)
	}
	if _, err := service.Remove(ctx, bench.owner(), crew, structuresapp.Decision{}); err != nil {
		t.Fatalf("remove: %v", err)
	}
	bench.waits(crew, true)
	bench.now = bench.now.Add(time.Minute)
	bench.close(seated, apiv3.SessionEndSessionLeft)
	if moved, err := service.RunWaitingChanges(ctx); err != nil || moved != 1 {
		t.Errorf("the last session is gone = %d, %v", moved, err)
	}
	if _, err := bench.crews.GetCrew(ctx, bench.user, crew); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("the removed crew: %v, want not found", err)
	}
	if left, err := bench.messages().GetThread(ctx, standing); err != nil || left.State != domain.ThreadStateClosed {
		t.Errorf("the thread of a removed crew = %+v, %v, want closed", left, err)
	}
}
