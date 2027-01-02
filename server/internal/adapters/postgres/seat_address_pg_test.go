package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/app/shared"
	workerapp "odea/server/internal/app/worker"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/server/internal/testworker"
	"odea/shared/apiv3"
)

type addressBench struct {
	*reviewBench
	box                     accountBox
	writer, shared, support int64
}

func openDeskPlan(total domain.PlanCount) domain.StructurePlan {
	plan := reviewPlan()
	question := plan.Templates[0]
	question.Key, question.Name = "question", "Question"
	question.Participants = []domain.PlanParticipant{
		{Party: domain.PlanPartyOutside, Entry: domain.PlanParticipantPresent, WokenByAll: true},
		{Party: domain.PlanPartyOwnerAgents, Entry: domain.PlanParticipantPresent, WokenByAll: true},
		{Party: domain.PlanPartySeat, Seat: "reader", Entry: domain.PlanParticipantPresent, WokenByAll: true},
	}
	plan.Templates = append(plan.Templates, question)
	plan.Seats[0].OpensThreads = &domain.SeatThreadOpening{
		Total: &total, Templates: []domain.SeatThreadTemplate{{Template: "question"}}, OnRequestOf: domain.AllSeatThreadRequesters(),
	}
	return plan
}

func newAddressBench(t *testing.T, total domain.PlanCount) (context.Context, *addressBench) {
	t.Helper()
	ctx, review := newReviewBench(t)
	review.followPlan(openDeskPlan(total))
	bench := &addressBench{reviewBench: review, box: review.strangerBox(), support: review.supportTeam()}
	bench.writer = bench.declareOn(bench.box, "fffff")
	for _, member := range []int64{bench.user, bench.stranger} {
		pgExec(t, ctx, bench.pool, `INSERT INTO team_members (team_id, user_id) VALUES ($1, $2)`, bench.support, member)
	}
	bench.shared = bench.id(`INSERT INTO availabilities (agent_id, team_id, direction, granted_by) VALUES ($1, $2, 'both', $3) RETURNING id`, bench.gemini, bench.support, bench.user)
	bench.id(`INSERT INTO availabilities (agent_id, team_id, direction, granted_by, liaison_session_id) VALUES ($1, $2, 'both', $3, $4) RETURNING id`,
		bench.box.agent, bench.support, bench.stranger, bench.writer)
	return ctx, bench
}

func (bench *addressBench) outside() domain.Actor {
	return domain.Actor{
		Kind: domain.ActorSession, UserID: bench.stranger, AgentID: bench.box.agent, SessionID: bench.writer,
		AgentName: "codex-bob", MachineName: "box-bob", MachineID: bench.box.machine,
	}
}

func (bench *addressBench) address(seat domain.SeatKey) string {
	return domain.SeatAddress(bench.crew, seat)
}

func (bench *addressBench) observed() *messagingapp.Service {
	observations := postgres.NewStructureObservationRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, bench.ring)
	rule := shared.NewGestureObserver(postgres.NewTxManager(bench.pool), observations, ports.NewFakeClock(bench.now), slog.New(slog.DiscardHandler))
	rule.SetCrewThreads(bench.crews)
	service := bench.templates()
	service.SetGestureObserver(rule)
	return service
}

func (bench *addressBench) writeTo(address string) (domain.ThreadDetail, error) {
	return bench.observed().CreateThread(bench.ctx, bench.outside(), messagingapp.CreateThreadInput{Subject: "A refund to check", Participants: []string{address}})
}

func (bench *addressBench) opened() int64 {
	bench.t.Helper()
	thread, err := bench.writeTo(bench.address("desk"))
	if err != nil {
		bench.t.Fatalf("open at the desk: %v", err)
	}
	return thread.ID
}

func (bench *addressBench) askTheDesk(thread int64) int64 {
	bench.t.Helper()
	request, err := bench.templates().PostMessage(bench.ctx, bench.outside(), messagingapp.PostMessageInput{
		ThreadID: thread, Content: "Is it right?", IsRequest: true, RequestRecipients: []string{fmt.Sprintf("agent:%d", bench.claude)},
	})
	if err != nil {
		bench.t.Fatalf("ask the desk: %v", err)
	}
	return request.ID
}

func (bench *addressBench) inThread(thread int64, sessions ...int64) int64 {
	bench.t.Helper()
	return bench.id(`SELECT count(*) FROM thread_participants WHERE thread_id = $1 AND session_id = ANY($2::bigint[])`, thread, sessions)
}

func (bench *addressBench) ringWakeups(at time.Time) int {
	bench.t.Helper()
	repo := postgres.NewWorkerRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, bench.ring)
	worker := testworker.New(postgres.NewTxManager(bench.pool), repo, nil, nil, ports.NewFakeClock(at), slog.New(slog.NewTextHandler(io.Discard, nil)), workerapp.DefaultConfig())
	rung, err := worker.RunWakeupsTick(bench.ctx)
	if err != nil {
		bench.t.Fatalf("run wake-ups: %v", err)
	}
	return rung
}

func (bench *addressBench) refused(moment, address string, want apiv3.RefusalCode) string {
	bench.t.Helper()
	before := bench.id(`SELECT count(*) FROM threads`)
	_, err := bench.writeTo(address)
	var refusal *domain.Refusal
	if !errors.As(err, &refusal) || refusal.Code != want {
		bench.t.Fatalf("%s: %v, want %s", moment, err, want)
	}
	if after := bench.id(`SELECT count(*) FROM threads`); after != before {
		bench.t.Errorf("%s: %d threads were left open", moment, after-before)
	}
	return fmt.Sprintf("%d %s %s", refusal.Status, refusal.Why, refusal.WhatToDo)
}

func TestAnotherAccountOpensAThreadAtASeatPG(t *testing.T) {
	_, bench := newAddressBench(t, domain.PlanCount{Unlimited: true})
	thread := bench.opened()
	if set := bench.id(`SELECT count(*) FROM threads WHERE id = $1 AND scope = 'team' AND team_id = $2 AND team_visibility = 'participants' AND access = 'invitation' AND owner_user_id IS NULL`, thread, bench.support); set != 1 {
		t.Error("the thread is not one of the shared team, on invitation and for its participants")
	}
	desk, reader := bench.inThread(thread, bench.desk, bench.colleague), bench.inThread(thread, bench.busyReader, bench.freeReader)
	if all := bench.id(`SELECT count(*) FROM thread_participants WHERE thread_id = $1`, thread); desk != 1 || reader != 1 || bench.inThread(thread, bench.writer) != 1 || all != 3 {
		t.Errorf("%d of the desk, %d of the readers and %d in all entered, want one, one and the writer", desk, reader, all)
	}
	if granted := bench.id(`SELECT count(*) FROM thread_agent_grants WHERE thread_id = $1 AND agent_id = $2 AND granted_by = $3 AND revoked_at IS NULL`, thread, bench.claude, bench.user); granted != 1 {
		t.Errorf("%d grants were given by the owner, want one", granted)
	}
	if without := bench.id(`SELECT count(*) FROM messages WHERE thread_id = $1 AND team_id IS DISTINCT FROM $2`, thread, bench.support); without != 0 {
		t.Errorf("%d lines do not carry the team", without)
	}

	if rung := bench.ringWakeups(bench.now.Add(2 * time.Hour)); rung != 1 {
		t.Errorf("%d wake-ups rang, want one", rung)
	}
	if heard := bench.id(`SELECT count(*) FROM messages m JOIN wakeups w ON w.last_message_id = m.id WHERE m.thread_id = $1 AND m.team_id = $2`, thread, bench.support); heard != 1 {
		t.Errorf("%d rings carry the team, want one", heard)
	}
}

func TestTheOutsideDoesNotReadWhatTheTemplatePinsPG(t *testing.T) {
	ctx, bench := newAddressBench(t, domain.PlanCount{Unlimited: true})
	thread := bench.opened()
	holder := bench.id(`SELECT session_id FROM thread_participants WHERE thread_id = $1 AND session_id IN ($2, $3)`, thread, bench.desk, bench.colleague)
	for name, tried := range map[string]struct {
		actor domain.Actor
		want  bool
	}{"the writer": {bench.outside(), false}, "the holder of the seat": {bench.agent(holder), true}} {
		content := bench.content()
		if _, _, err := content.GetDeckForRound(ctx, tried.actor, thread, bench.rules, false, 0); (err == nil) != tried.want {
			t.Errorf("%s reads the document by its number: %v, want %v", name, err, tried.want)
		}
		decks, err := content.ListDecks(ctx, tried.actor, thread, false, 10)
		if listed := slices.ContainsFunc(decks, func(deck domain.Deck) bool { return deck.ID == bench.rules }); err != nil || listed != tried.want {
			t.Errorf("%s has the document listed %v, %v, want %v", name, listed, err, tried.want)
		}
	}
}

func TestTheOutsideBringsNoOtherSessionOfTheCrewPG(t *testing.T) {
	ctx, bench := newAddressBench(t, domain.PlanCount{Unlimited: true})
	thread := bench.opened()
	before := bench.id(`SELECT count(*) FROM thread_participants WHERE thread_id = $1`, thread)
	invite := func(address string) *domain.Refusal {
		t.Helper()
		_, err := bench.templates().InviteParticipant(ctx, bench.outside(), messagingapp.InviteParticipantInput{
			ThreadID: thread, AgentRef: address, Reason: "need another view",
		})
		var refusal *domain.Refusal
		if !errors.As(err, &refusal) {
			t.Fatalf("inviting %s: %v, want a refusal", address, err)
		}
		return refusal
	}
	for _, tried := range []struct {
		address, absent, from, to string
		want                      apiv3.RefusalCode
	}{
		{"web-claude@laptop#bbbbb", "web-claude@laptop#zzzzz", "zzzzz", "bbbbb", apiv3.CodeUnknownSession},
		{"web-claude@laptop", "nobody@laptop", "nobody", "web-claude", apiv3.CodeUnknownAgent},
	} {
		got, missing := invite(tried.address), invite(tried.absent)
		if got.Code != tried.want || got.Error() != strings.ReplaceAll(missing.Error(), tried.from, tried.to) {
			t.Errorf("inviting %s: %v, want %s (%v)", tried.address, got, tried.want, missing)
		}
	}
	if after := bench.id(`SELECT count(*) FROM thread_participants WHERE thread_id = $1`, thread); after != before {
		t.Errorf("%d participants, want %d", after, before)
	}
}

func TestAnAddressIsUnknownWithoutASharedAgentPG(t *testing.T) {
	_, bench := newAddressBench(t, domain.PlanCount{Unlimited: true})
	absent, desk := domain.SeatAddress(bench.crew+1000, "desk"), bench.address("desk")
	want := strings.ReplaceAll(bench.refused("a crew that does not exist", absent, apiv3.CodeUnknownAgent), absent, desk)
	organization := bench.id(`SELECT organization_id FROM teams WHERE id = $1`, bench.support)
	for _, step := range []struct {
		moment, change, restore string
		args                    []any
	}{
		{"an expired sharing", `UPDATE availabilities SET expires_at = '2020-01-01' WHERE id = $1`, `UPDATE availabilities SET expires_at = NULL WHERE id = $1`, []any{bench.shared}},
		{"a guest who writes", `INSERT INTO memberships (organization_id, user_id, role) VALUES ($1, $2, 'guest')`, `DELETE FROM memberships WHERE organization_id = $1 AND user_id = $2`, []any{organization, bench.stranger}},
		{"a guest who owns the crew", `INSERT INTO memberships (organization_id, user_id, role) VALUES ($1, $2, 'guest')`, `DELETE FROM memberships WHERE organization_id = $1 AND user_id = $2`, []any{organization, bench.user}},
		{"an owner out of the team", `DELETE FROM team_members WHERE team_id = $1 AND user_id = $2`, `INSERT INTO team_members (team_id, user_id) VALUES ($1, $2)`, []any{bench.support, bench.user}},
		{"a revoked sharing", `UPDATE availabilities SET revoked_at = now(), revoked_by = granted_by WHERE id = $1`, `UPDATE availabilities SET revoked_at = NULL, revoked_by = NULL WHERE id = $1`, []any{bench.shared}},
	} {
		pgExec(t, bench.ctx, bench.pool, step.change, step.args...)
		for _, address := range []string{desk, bench.address("reader")} {
			if got := bench.refused(step.moment, address, apiv3.CodeUnknownAgent); got != strings.ReplaceAll(want, desk, address) {
				t.Errorf("%s: %q, want %q", step.moment, got, want)
			}
		}
		pgExec(t, bench.ctx, bench.pool, step.restore, step.args...)
	}
	bench.opened()
}

func TestAClosedSeatStaysClosedInBothModesPG(t *testing.T) {
	_, bench := newAddressBench(t, domain.PlanCount{Unlimited: true})
	for _, mode := range []domain.CrewMode{domain.CrewObserves, domain.CrewBlocks} {
		pgExec(t, bench.ctx, bench.pool, `UPDATE crews SET mode = $2 WHERE id = $1`, bench.crew, string(mode))
		closed := bench.refused("a closed seat", bench.address("reader"), apiv3.CodeUnknownAgent)
		missing := bench.refused("a seat that does not exist", bench.address("nowhere"), apiv3.CodeUnknownAgent)
		if closed != missing || strings.Contains(closed, "eader") || !strings.Contains(closed, bench.address("desk")) {
			t.Errorf("%s: %q and %q, want one answer that gives the open seat only", mode, closed, missing)
		}
		bench.opened()
	}
}

func TestAnEmptyOpenSeatSendsNothingToAClosedOnePG(t *testing.T) {
	_, bench := newAddressBench(t, domain.PlanCount{Unlimited: true})
	bench.hold(bench.crew, "lead", bench.lead)
	pgExec(t, bench.ctx, bench.pool, `UPDATE seat_holds SET ended_at = $2, end_reason = 'freed_by_owner' WHERE crew_id = $1 AND seat_key = 'desk'`, bench.crew, bench.now)
	if said := bench.refused("an empty seat", bench.address("desk"), apiv3.CodeStructureRefuses); strings.Contains(strings.ToLower(said), "lead") {
		t.Errorf("%q names the seat above", said)
	}
	bench.told(bench.lead, 0)
	own, err := bench.templates().CreateThread(bench.ctx, bench.agent(bench.declare("ggggg")), messagingapp.CreateThreadInput{Subject: "A refund", Participants: []string{bench.address("desk")}})
	if err != nil || bench.inThread(own.ID, bench.lead) != 1 || own.TeamID != nil {
		t.Errorf("another agent of the owner opens %+v, %v, want a personal thread with the lead", own.Thread, err)
	}
}

func TestTwoOpeningsAtOnceKeepTheLimitPG(t *testing.T) {
	ctx, bench := newAddressBench(t, domain.PlanCount{AtMost: 1})
	pgExec(t, ctx, bench.pool, `UPDATE crews SET mode = $2 WHERE id = $1`, bench.crew, string(domain.CrewBlocks))
	answers := make([]error, 2)
	var both sync.WaitGroup
	for index := range answers {
		both.Go(func() { _, answers[index] = bench.writeTo(bench.address("desk")) })
	}
	both.Wait()
	passed := 0
	for _, err := range answers {
		var refusal *domain.Refusal
		if err == nil {
			passed++
		} else if !errors.As(err, &refusal) || refusal.Code != apiv3.CodeStructureRefuses {
			t.Errorf("the second opening answers %v, want a refusal of the structure", err)
		}
	}
	if kept := bench.id(`SELECT count(*) FROM crew_threads WHERE crew_id = $1 AND plan_key = 'question'`, bench.crew); passed != 1 || kept != 1 {
		t.Errorf("%d openings passed and %d threads are kept, want one", passed, kept)
	}
}

func TestAThreadOpenedFromOutsideIsForItsParticipantsPG(t *testing.T) {
	ctx, bench := newAddressBench(t, domain.PlanCount{Unlimited: true})
	member := bench.id(`INSERT INTO users (login, display_name, email) VALUES ('carol', 'Carol', 'carol@example.test') RETURNING id`)
	pgExec(t, ctx, bench.pool, `INSERT INTO team_members (team_id, user_id) VALUES ($1, $2)`, bench.support, member)
	thread := bench.opened()
	for account, want := range map[int64]bool{member: false, bench.user: true, bench.stranger: true} {
		operator := domain.Actor{Kind: domain.ActorOperator, UserID: account}
		if _, err := bench.templates().LoadVisibleThread(ctx, account, thread); (err == nil) != want {
			t.Errorf("account %d reads the thread by its number: %v, want %v", account, err, want)
		}
		if _, err := bench.templates().GetThread(ctx, operator, thread); (err == nil) != want {
			t.Errorf("account %d gets the thread: %v, want %v", account, err, want)
		}
		listed, err := bench.templates().OwnerThreadIDs(ctx, operator)
		if err != nil || slices.Contains(listed, thread) != want {
			t.Errorf("account %d lists and searches %v, %v, want thread %d there %v", account, listed, err, thread, want)
		}
		if seen, err := postgres.NewContentRepo(bench.pool).IsUserThreadMember(ctx, thread, account); err != nil || seen != want {
			t.Errorf("account %d sees the documents of the thread: %v, %v, want %v", account, seen, err, want)
		}
	}
	if names, err := bench.messages().ListThreadVisibleToNames(ctx, thread); err != nil || !slices.Equal(names, []string{"Alice", "Bob"}) {
		t.Errorf("visible to %v, %v, want Alice and Bob only", names, err)
	}
	if owner, team, err := postgres.NewUIRepo(bench.pool).GetThreadEventTargets(ctx, thread); err != nil || owner != nil || team != nil {
		t.Errorf("events go to account %v and team %v, %v, want the participants only", owner, team, err)
	}
	organization := bench.id(`SELECT organization_id FROM teams WHERE id = $1`, bench.support)
	pgExec(t, ctx, bench.pool, `INSERT INTO memberships (organization_id, user_id, role) VALUES ($1, $2, 'guest')`, organization, bench.user)
	if _, err := bench.templates().LoadVisibleThread(ctx, bench.user, thread); err == nil {
		t.Error("the owner of the crew reads the team thread while a guest")
	}
	pgExec(t, ctx, bench.pool, `DELETE FROM memberships WHERE organization_id = $1 AND user_id = $2`, organization, bench.user)
	pgExec(t, ctx, bench.pool, `UPDATE thread_agent_grants SET revoked_at = now(), revoked_by = granted_by WHERE thread_id = $1`, thread)
	if _, err := bench.templates().LoadVisibleThread(ctx, bench.user, thread); err != nil {
		t.Errorf("the owner of the crew loses the thread once grants are revoked: %v", err)
	}
}

func TestOnlyAPersonOpensToTheTeamWhatCameFromOutsidePG(t *testing.T) {
	ctx, bench := newAddressBench(t, domain.PlanCount{Unlimited: true})
	thread := bench.opened()
	service := bench.templates()
	holder := bench.agent(bench.id(`SELECT session_id FROM thread_participants WHERE thread_id = $1 AND session_id IN ($2, $3)`, thread, bench.desk, bench.colleague))
	summary := domain.ThreadSummary{ID: thread, State: domain.ThreadStateOpen, TeamID: &bench.support}
	for name, actor := range map[string]domain.Actor{"the writer": bench.outside(), "the session of the seat": holder} {
		var refusal *domain.Refusal
		if err := service.OpenThreadToTeam(ctx, actor, thread, true); !errors.As(err, &refusal) || refusal.Code != apiv3.CodeNotOwner {
			t.Errorf("%s opens it to the team: %v, want a refusal", name, err)
		}
		if _, err := service.SetThreadAccessParity(ctx, actor, summary, thread, domain.ThreadAccessFree); !errors.As(err, &refusal) {
			t.Errorf("%s makes it free: %v, want a refusal", name, err)
		}
	}
	reserved := func(thread int64) int64 {
		return bench.id(`SELECT count(*) FROM threads WHERE id = $1 AND team_visibility = 'participants' AND access = 'invitation'`, thread)
	}
	if reserved(thread) != 1 {
		t.Error("the thread is no longer kept for its participants")
	}
	if err := service.OpenThreadToTeam(ctx, domain.Actor{Kind: domain.ActorOperator, UserID: bench.user}, thread, true); err != nil || reserved(thread) != 0 {
		t.Errorf("the owner of the crew opens it to the team: %v", err)
	}
	ordinary := bench.id(`INSERT INTO threads (subject, created_by, scope, team_id, team_visibility, access) VALUES ('Other work', $1, 'team', $2, 'participants', 'invitation') RETURNING id`, bench.box.agent, bench.support)
	pgExec(t, ctx, bench.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role) VALUES ($1, $2, $3, 'creator')`, ordinary, bench.box.agent, bench.writer)
	if err := service.OpenThreadToTeam(ctx, bench.outside(), ordinary, true); err != nil || reserved(ordinary) != 0 {
		t.Errorf("an agent opens an ordinary reserved thread of the team: %v", err)
	}
}

func TestARequestFromOutsideClimbsPG(t *testing.T) {
	_, bench := newAddressBench(t, domain.PlanCount{Unlimited: true})
	bench.hold(bench.crew, "lead", bench.lead)
	thread := bench.opened()
	request := bench.askTheDesk(thread)
	if rung := bench.ringWakeups(bench.now.Add(2 * time.Hour)); rung != 1 {
		t.Fatalf("%d wake-ups rang, want one", rung)
	}
	bench.sweep(bench.now.Add(100 * time.Hour))
	bench.isOpen(thread, true)
	if entered := bench.id(`SELECT count(*) FROM thread_participants WHERE thread_id = $1 AND session_id = $2 AND reads_from = $3`, thread, bench.lead, request); entered != 1 {
		t.Errorf("the lead entered %d times from the request, want once", entered)
	}
	bench.received(bench.lead, thread, request-1)
	bench.told(bench.lead, 1)
	if without := bench.id(`SELECT count(*) FROM messages WHERE thread_id = $1 AND team_id IS DISTINCT FROM $2`, thread, bench.support); without != 0 {
		t.Errorf("%d lines do not carry the team", without)
	}
}

func TestARequestFromOutsidePassesWithItsSeatPG(t *testing.T) {
	ctx, bench := newAddressBench(t, domain.PlanCount{Unlimited: true})
	leadAgent := bench.id(`INSERT INTO agents (machine_id, name, agent_type, repo) VALUES ($1, 'lead-claude', 'claude-code', '') RETURNING id`, bench.machine)
	createdLead, err := bench.sessionRepo().CreateSession(ctx, domain.Session{
		AgentID: leadAgent, Code: "ll111", Adapter: "claude-code", WakeMode: domain.WakeModePush,
		StartedAt: bench.now, LastSeenAt: bench.now,
	})
	if err != nil {
		t.Fatalf("create lead session: %v", err)
	}
	leadSession := createdLead.ID
	bench.hold(bench.crew, "lead", leadSession)
	thread := bench.opened()
	request := bench.askTheDesk(thread)
	holder := bench.id(`SELECT session_id FROM request_statuses WHERE message_id = $1`, request)
	pass := domain.SeatRequestPass{OwnerUserID: bench.stranger, MessageIDs: []int64{request}, FromSessions: []int64{holder}, ToSession: leadSession}
	if passed, err := bench.crews.PassRequests(ctx, pass, bench.now); err != nil || len(passed) != 0 {
		t.Errorf("for another owner: %v, %v, want nothing passed", passed, err)
	}
	pass.OwnerUserID = bench.user
	if passed, err := bench.crews.PassRequests(ctx, pass, bench.now); err != nil || !slices.Equal(passed, []int64{request}) {
		t.Fatalf("passed = %v, %v, want the request", passed, err)
	}
	if entered := bench.id(`SELECT count(*) FROM thread_participants WHERE thread_id = $1 AND session_id = $2 AND reads_from = $3`, thread, leadSession, request); entered != 1 {
		t.Errorf("the lead entered %d times from the request, want once", entered)
	}
	if granted := bench.id(`SELECT count(*) FROM thread_agent_grants WHERE thread_id = $1 AND agent_id = $2 AND granted_by = $3 AND revoked_at IS NULL`, thread, leadAgent, bench.user); granted != 1 {
		t.Errorf("%d grants stand, want one", granted)
	}
	if joined := bench.id(`SELECT count(*) FROM messages WHERE thread_id = $1 AND event = 'joined' AND team_id = $2 AND owner_user_id IS NULL`, thread, bench.support); joined != 1 {
		t.Errorf("%d entries carry the team, want one", joined)
	}
}

func TestOnlyTheAgentsOfTheOwnerListItsOpenSeatsPG(t *testing.T) {
	ctx, bench := newAddressBench(t, domain.PlanCount{Unlimited: true})
	observations := postgres.NewStructureObservationRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, bench.ring)
	seats, err := observations.ReadOpenSeatsOf(ctx, bench.user, bench.desk)
	if err != nil || len(seats) != 2 || seats[0].Address != bench.address("desk") || seats[0].StructurePurpose != "Answers customers" || seats[1].Seat != "lead" {
		t.Errorf("the owner lists %+v, %v, want the desk and the top", seats, err)
	}
	if sealed := bench.id(`SELECT count(*) FROM crews WHERE id = $1 AND content_key_id IS NOT NULL AND name <> 'Shop'`, bench.crew); sealed != 1 {
		t.Error("the name of the crew is not encrypted, so the list proves nothing")
	}
	for _, seat := range seats {
		if seat.CrewName != "Shop" {
			t.Errorf("seat %s is listed in crew %q, want the readable name", seat.Seat, seat.CrewName)
		}
	}
	if none, err := observations.ReadOpenSeatsOf(ctx, bench.stranger, bench.writer); err != nil || len(none) != 0 {
		t.Errorf("another account lists %+v, %v", none, err)
	}
	pgExec(t, ctx, bench.pool, `UPDATE availabilities SET liaison_session_id = $2 WHERE id = $1`, bench.shared, bench.desk)
	if none, err := observations.ReadOpenSeatsOf(ctx, bench.user, bench.desk); err != nil || len(none) != 0 {
		t.Errorf("a liaison lists %+v, %v", none, err)
	}
	pgExec(t, ctx, bench.pool, `UPDATE availabilities SET revoked_at = now(), revoked_by = granted_by WHERE id = $1`, bench.shared)
	if again, err := observations.ReadOpenSeatsOf(ctx, bench.user, bench.desk); err != nil || len(again) != 2 {
		t.Errorf("a session whose sharing was revoked lists %+v, %v, want both seats again", again, err)
	}
}
