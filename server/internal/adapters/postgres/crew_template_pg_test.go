package postgres_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/app/shared"
	structuresapp "odea/server/internal/app/structures"
	workerapp "odea/server/internal/app/worker"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/server/internal/testmessaging"
	"odea/server/internal/testworker"
	"odea/shared/apiv3"
)

func (bench *structureBench) templates() *messagingapp.Service {
	return testmessaging.NewWithCrews(postgres.NewTxManager(bench.pool), bench.messages(), bench.crews, postgres.NewAuthRepo(bench.pool), nil, ports.NewFakeClock(bench.now))
}

func (bench *structureBench) sweep(now time.Time) {
	bench.t.Helper()
	repo := postgres.NewWorkerRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, bench.ring)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	worker := testworker.New(postgres.NewTxManager(bench.pool), repo, nil, nil, ports.NewFakeClock(now), logger, workerapp.DefaultConfig())
	if _, err := worker.SweepThreadFreshness(bench.ctx, now); err != nil {
		bench.t.Fatalf("sweep: %v", err)
	}
}

func reviewPlan() domain.StructurePlan {
	plan := supportPlan("")
	lead, reader := plan.Seats[0], plan.Seats[0]
	plan.Seats[0].Above = "lead"
	plan.Seats[0].OpensThreads = &domain.SeatThreadOpening{Templates: []domain.SeatThreadTemplate{{Template: "review"}, {Template: "plain"}, {Template: "incident"}}}
	lead.Key, lead.Name = "lead", "Lead"
	reader.Key, reader.Name, reader.Above = "reader", "Reader", "lead"
	plan.Seats = append(plan.Seats, lead, reader)
	present := func(seat domain.SeatKey) domain.PlanParticipant {
		return domain.PlanParticipant{Party: domain.PlanPartySeat, Seat: seat, Entry: domain.PlanParticipantPresent, WokenByAll: true}
	}
	plan.Threads[0].Participants = append(plan.Threads[0].Participants, present("lead"), present("reader"))
	review := domain.PlanThread{
		Key: "review", Name: "Review", Goal: "Review a change of {name}",
		Participants: []domain.PlanParticipant{present("desk"), present("reader"), {Party: domain.PlanPartyOwner, Entry: domain.PlanParticipantPresent}},
		Wakeups:      []domain.PlanWakeup{{After: domain.PlanDuration(time.Hour), Seats: []domain.SeatKey{"reader"}, Text: "Look"}},
		Documents:    []domain.PlanDocumentKey{"rules"},
		End:          domain.PlanThreadEnd{Kind: domain.PlanThreadEndsAfterAnswer, Seats: []domain.SeatKey{"reader"}},
	}
	plain := review
	plain.Key, plain.Wakeups, plain.Documents = "plain", nil, nil
	incident := plain
	incident.Key, incident.Participants = "incident", []domain.PlanParticipant{present("desk"), {Party: domain.PlanPartySeat, Seat: "reader", Entry: domain.PlanParticipantMayEnter}}
	plan.Templates = []domain.PlanThread{review, plain, incident}
	return plan
}

type reviewBench struct {
	*structureBench
	structure, crew        int64
	desk, colleague, lead  int64
	rules                  int64
	busyReader, freeReader int64
}

func newReviewBench(t *testing.T) (context.Context, *reviewBench) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	elsewhere := bench.id(`INSERT INTO threads (subject, created_by, scope, owner_user_id) VALUES ('Rules', $1, 'personal', $2) RETURNING id`, bench.claude, bench.user)
	rules := bench.id(`INSERT INTO decks (thread_id, title, owner_agent) VALUES ($1, 'Rules', $2) RETURNING id`, elsewhere, bench.claude)
	structure := bench.create(reviewPlan(), map[domain.PlanDocumentKey]int64{"rules": rules})
	crew, err := bench.crews.CreateCrew(ctx, bench.user, domain.Crew{StructureID: structure, Version: 1, Name: "Shop", Mode: domain.CrewObserves, CreatedAt: bench.now})
	if err != nil {
		t.Fatalf("create the crew: %v", err)
	}
	review := &reviewBench{
		structureBench: bench, structure: structure, crew: crew, rules: rules, desk: bench.declare("aaaaa"), lead: bench.declare("bbbbb"),
		busyReader: bench.declare("ccccc"), freeReader: bench.declare("ddddd"), colleague: bench.declare("eeeee"),
	}
	bench.hold(crew, "desk", review.desk)
	bench.hold(crew, "desk", review.colleague)
	bench.hold(crew, "reader", review.busyReader)
	bench.hold(crew, "reader", review.freeReader)
	return ctx, review
}

func (bench *reviewBench) openFrom(template string) int64 {
	bench.t.Helper()
	opened, err := bench.templates().CreateThread(bench.ctx, bench.agent(bench.desk), messagingapp.CreateThreadInput{Subject: "Review the till", Template: template})
	if err != nil {
		bench.t.Fatalf("open from %q: %v", template, err)
	}
	return opened.ID
}

func (bench *reviewBench) ask(thread int64, address string) int64 {
	bench.t.Helper()
	request, err := bench.templates().PostMessage(bench.ctx, bench.agent(bench.desk), messagingapp.PostMessageInput{
		ThreadID: thread, Content: "Is it right?", IsRequest: true, RequestRecipients: []string{address},
	})
	if err != nil {
		bench.t.Fatalf("ask %s: %v", address, err)
	}
	return request.ID
}

func (bench *reviewBench) isOpen(thread int64, want bool) {
	bench.t.Helper()
	if got := bench.id(`SELECT count(*) FROM threads WHERE id = $1 AND state = 'open'`, thread) == 1; got != want {
		bench.t.Errorf("thread %d is open = %v, want %v", thread, got, want)
	}
}

func TestAThreadOpensFromATemplatePG(t *testing.T) {
	ctx, bench := newReviewBench(t)
	bench.ask(bench.openFrom("plain"), "web-claude@laptop#ccccc")
	thread := bench.openFrom("review")
	if entered := bench.id(`SELECT count(*) FROM thread_participants WHERE thread_id = $1 AND session_id IN ($2, $3)`, thread, bench.desk, bench.freeReader); entered != 2 {
		t.Errorf("%d of the opener and the least busy reader entered", entered)
	}
	if others := bench.id(`SELECT count(*) FROM thread_participants WHERE thread_id = $1 AND session_id IN ($2, $3, $4)`, thread, bench.busyReader, bench.colleague, bench.lead); others != 0 {
		t.Errorf("%d sessions that the template does not call entered", others)
	}
	if owner := bench.id(`SELECT count(*) FROM thread_participants p JOIN agents a ON a.id = p.agent_id WHERE p.thread_id = $1 AND a.agent_type = 'human'`, thread); owner != 1 {
		t.Errorf("the owner entered %d times", owner)
	}
	if pinned := bench.id(`SELECT document_id FROM crew_thread_pins WHERE thread_id = $1 AND document_key = 'rules'`, thread); pinned != bench.rules {
		t.Errorf("document %d is pinned, want %d", pinned, bench.rules)
	}
	if set := bench.id(`SELECT count(*) FROM crew_wakeups c JOIN wakeups w ON w.id = c.wakeup_id WHERE w.thread_id = $1 AND c.plan_object = 'template' AND c.plan_constraint = 'wakeups' AND w.first_fire_at = $2`, thread, bench.now.Add(time.Hour)); set != 1 {
		t.Errorf("%d wake-ups were set from the template", set)
	}

	later := reviewPlan()
	later.Templates[0].End = domain.PlanThreadEnd{Kind: domain.PlanThreadEndsFreely}
	if _, err := bench.service().Save(ctx, bench.owner(), bench.structure, 1, structuresapp.Draft{
		Name: "Support", Purpose: "Answers customers", Plan: later, Documents: map[domain.PlanDocumentKey]int64{"rules": bench.rules},
	}, true); err != nil {
		t.Fatalf("save a later version: %v", err)
	}
	origin, found, err := bench.crews.FindCrewThread(ctx, thread)
	if err != nil || !found || origin.Version != 1 || origin.Key != "review" || origin.OpenedBy != "desk" || origin.End.Kind != domain.PlanThreadEndsAfterAnswer {
		t.Errorf("origin = %+v, %v, want the version it opened with", origin, err)
	}
}

func TestAThreadThatWaitsForItsAnswerStaysOpenPG(t *testing.T) {
	_, bench := newReviewBench(t)
	bench.hold(bench.crew, "lead", bench.lead)
	thread := bench.openFrom("plain")
	quiet := bench.now.Add(100 * time.Hour)
	bench.sweep(quiet)
	bench.sweep(quiet.Add(time.Hour))
	bench.isOpen(thread, true)
	bench.told(bench.lead, 1)

	request := bench.ask(thread, "web-claude@laptop#ccccc")
	pgExec(t, bench.ctx, bench.pool, `UPDATE request_statuses SET started_at = $2, done_at = $2, result = 'Right' WHERE message_id = $1`, request, bench.now)
	pgExec(t, bench.ctx, bench.pool, `INSERT INTO auto_answers (message_id, status, planned_at, sent_at) VALUES ($1, 'sent', $2, $2)`, request, bench.now)
	bench.sweep(quiet.Add(2 * time.Hour))
	bench.isOpen(thread, true)
	pgExec(t, bench.ctx, bench.pool, `DELETE FROM auto_answers WHERE message_id = $1`, request)
	bench.sweep(quiet.Add(3 * time.Hour))
	bench.isOpen(thread, false)
	bench.told(bench.lead, 1)
}

func TestACrewInBlockFollowsItsTemplatePG(t *testing.T) {
	ctx, bench := newReviewBench(t)
	pgExec(t, ctx, bench.pool, `UPDATE crews SET mode = $2 WHERE id = $1`, bench.crew, string(domain.CrewBlocks))
	observations := postgres.NewStructureObservationRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, bench.ring)
	rule := shared.NewGestureObserver(postgres.NewTxManager(bench.pool), observations, ports.NewFakeClock(bench.now), slog.New(slog.DiscardHandler))
	rule.SetCrewThreads(bench.crews)
	service := bench.templates()
	service.SetGestureObserver(rule)

	opened, err := service.CreateThread(ctx, bench.agent(bench.desk), messagingapp.CreateThreadInput{Subject: "Review the till", Template: "plain"})
	if err != nil {
		t.Fatalf("open from the template: %v", err)
	}
	if foreseen := bench.id(`SELECT count(*) FROM structure_observations WHERE thread_id = $1 AND gesture = 'open_thread' AND verdict = 'yes' AND reason = 'foreseen'`, opened.ID); foreseen != 1 {
		t.Errorf("the opening is foreseen %d times, want one", foreseen)
	}
	closing := messagingapp.CloseThreadInput{ThreadID: opened.ID, Conclusion: "The till is right", Confirm: true}
	_, err = service.CloseThread(ctx, bench.agent(bench.desk), closing)
	var refusal *domain.Refusal
	if !errors.As(err, &refusal) || refusal.Code != apiv3.CodeStructureRefuses {
		t.Errorf("closing before the answer gives %v, want a refusal of the structure", err)
	}
	bench.isOpen(opened.ID, true)

	request := bench.ask(opened.ID, "web-claude@laptop#ccccc")
	pgExec(t, ctx, bench.pool, `UPDATE request_statuses SET started_at = $2, done_at = $2, result = 'Right' WHERE message_id = $1`, request, bench.now)
	if _, err := service.CloseThread(ctx, bench.agent(bench.desk), closing); err != nil {
		t.Errorf("closing after the answer: %v", err)
	}
	bench.isOpen(opened.ID, false)
}

func TestAnAwaitedThreadWithNobodyAboveSaysSoOncePG(t *testing.T) {
	ctx, bench := newReviewBench(t)
	thread := bench.openFrom("plain")
	before := bench.id(`SELECT count(*) FROM messages WHERE thread_id = $1`, thread)
	bench.sweep(bench.now.Add(100 * time.Hour))
	bench.sweep(bench.now.Add(300 * time.Hour))
	bench.isOpen(thread, true)
	if said := bench.id(`SELECT count(*) FROM messages WHERE thread_id = $1`, thread) - before; said != 1 {
		t.Errorf("%d lines were written in the quiet thread, want one", said)
	}
	if named := bench.id(`SELECT count(*) FROM messages WHERE thread_id = $1 AND event = 'answer_missing'`, thread); named != 1 {
		t.Errorf("%d lines carry the event of the missing answer, want one", named)
	}

	ordinary, err := bench.templates().CreateThread(ctx, bench.agent(bench.desk), messagingapp.CreateThreadInput{
		Subject: "Ordinary work", Participants: []string{"web-claude@laptop#ccccc"},
	})
	if err != nil {
		t.Fatalf("open without a template: %v", err)
	}
	bench.sweep(bench.now.Add(100 * time.Hour))
	bench.isOpen(ordinary.ID, false)
}

func TestASleepingReaderEntersWhenNobodyElseHoldsTheSeatPG(t *testing.T) {
	_, bench := newReviewBench(t)
	sleep := func(session int64) {
		bench.pending(session, "hibernated")
		pgExec(t, bench.ctx, bench.pool, `UPDATE sessions SET ended_at = $2 WHERE id = $1`, session, bench.now)
	}
	sleep(bench.busyReader)
	bench.present(bench.openFrom("plain"), bench.desk, bench.freeReader)
	sleep(bench.freeReader)
	bench.present(bench.openFrom("plain"), bench.desk, bench.busyReader)
}

func TestTheLastMessageOfAThreadFromATemplateDoesNotGoBackPG(t *testing.T) {
	_, bench := newReviewBench(t)
	thread := bench.openFrom("plain")
	last := bench.id(`SELECT max(id) FROM messages WHERE thread_id = $1`, thread)
	if kept := bench.id(`SELECT last_message_id FROM threads WHERE id = $1`, thread); kept != last {
		t.Errorf("the last message of the thread is %d, want %d", kept, last)
	}
}

func TestTheFollowedVersionSaysWhoEntersAThreadOfATemplatePG(t *testing.T) {
	ctx, bench := newReviewBench(t)
	enters := func(moment string, thread, session int64, want bool) {
		t.Helper()
		if _, err := bench.templates().JoinThread(ctx, bench.agent(session), thread, "to help"); (err == nil) != want {
			t.Errorf("%s: %v, want entered %v", moment, err, want)
		}
	}
	thread := bench.openFrom("incident")
	enters("a seat that the template does not name", thread, bench.lead, false)
	enters("a seat that may enter", thread, bench.freeReader, true)
	enters("a second session of that seat", thread, bench.busyReader, false)

	next := bench.openFrom("incident")
	later := reviewPlan()
	later.Templates = later.Templates[:2]
	version := bench.create(later, map[domain.PlanDocumentKey]int64{"rules": bench.rules})
	pgExec(t, ctx, bench.pool, `UPDATE crews SET structure_id = $2, version_number = 1 WHERE id = $1`, bench.crew, version)
	enters("a template that the followed version no longer has", next, bench.freeReader, false)
	bench.present(thread, bench.desk, bench.freeReader)
}

func TestASeatOfATemplateSleepsThroughOrdinaryMessagesPG(t *testing.T) {
	ctx, bench := newReviewBench(t)
	joined := bench.openFrom("incident")
	if _, err := bench.templates().JoinThread(ctx, bench.agent(bench.freeReader), joined, "to help"); err != nil {
		t.Fatalf("join: %v", err)
	}
	bench.wokenByAll(joined, bench.desk, true)
	bench.wokenByAll(joined, bench.freeReader, false)
	invited := bench.openFrom("incident")
	if _, err := bench.templates().InviteParticipant(ctx, bench.agent(bench.desk), messagingapp.InviteParticipantInput{ThreadID: invited, AgentRef: "web-claude@laptop#ddddd", Reason: "to help"}); err != nil {
		t.Fatalf("invite: %v", err)
	}
	bench.wokenByAll(invited, bench.freeReader, false)

	bench.ask(bench.openFrom("plain"), "web-claude@laptop#ccccc")
	ordinary := bench.openFrom("plain")
	bench.wokenByAll(ordinary, bench.freeReader, true)
	quiet := reviewPlan()
	quiet.Templates[1].Participants[1].WokenByAll = false
	version := bench.create(quiet, map[domain.PlanDocumentKey]int64{"rules": bench.rules})
	pgExec(t, ctx, bench.pool, `UPDATE crews SET structure_id = $2, version_number = 1 WHERE id = $1`, bench.crew, version)
	opened := bench.openFrom("plain")
	bench.wokenByAll(opened, bench.desk, true)
	bench.wokenByAll(opened, bench.freeReader, false)
	bench.wokenByAll(ordinary, bench.freeReader, true)
}
