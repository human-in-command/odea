package postgres_test

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/adapters/postgres"
	contentapp "odea/server/internal/app/content"
	messagingapp "odea/server/internal/app/messaging"
	structuresapp "odea/server/internal/app/structures"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
	"odea/server/internal/testhttp"
	"odea/server/internal/testmessaging"
	"odea/server/internal/testorchestration"
	"odea/shared/apiv3"
)

func (bench *structureBench) owner() domain.Actor {
	return domain.Actor{Kind: domain.ActorOperator, UserID: bench.user, UserLogin: "alice"}
}

func (bench *structureBench) agent(session int64) domain.Actor {
	return domain.Actor{
		Kind: domain.ActorSession, UserID: bench.user, AgentID: bench.claude, SessionID: session,
		AgentName: "web-claude", MachineName: "laptop", MachineID: bench.machine,
	}
}

func (bench *structureBench) messages() *postgres.MessagingRepo {
	return postgres.NewMessagingRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, bench.ring)
}

func (bench *structureBench) messaging() *messagingapp.Service {
	return testmessaging.New(postgres.NewTxManager(bench.pool), bench.messages(), postgres.NewAuthRepo(bench.pool), nil, ports.RealClock{})
}

func (bench *structureBench) content() *contentapp.Service {
	repo := postgres.NewContentRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, bench.ring)
	return testhttp.NewTestContentService(postgres.NewTxManager(bench.pool), repo, nil, ports.RealClock{}, bench.ring)
}

func (bench *structureBench) install(plan domain.StructurePlan, documents map[domain.PlanDocumentKey]int64) int64 {
	bench.t.Helper()
	view, err := bench.service().Install(bench.ctx, bench.owner(), structuresapp.CrewSetup{
		StructureID: bench.create(plan, documents), Version: 1, Name: "Shop", Mode: domain.CrewObserves,
	})
	if err != nil || len(view.Crews) != 1 {
		bench.t.Fatalf("install: %+v, %v", view.Crews, err)
	}
	return view.Crews[0].ID
}

func (bench *structureBench) remove(crew int64) {
	bench.t.Helper()
	if _, err := bench.service().Remove(bench.ctx, bench.owner(), crew, structuresapp.Decision{IsAppliedNow: true}); err != nil {
		bench.t.Fatalf("remove crew %d: %v", crew, err)
	}
}

func (bench *structureBench) follow(crew, structure int64) {
	bench.t.Helper()
	if _, err := bench.service().Replace(bench.ctx, bench.owner(), crew, structure, 1, structuresapp.Decision{IsAppliedNow: true}); err != nil {
		bench.t.Fatalf("crew %d follows structure %d: %v", crew, structure, err)
	}
}

func (bench *structureBench) standing(crew int64) int64 {
	bench.t.Helper()
	threads, err := bench.crews.ListStandingThreads(bench.ctx, crew)
	if err != nil || len(threads) != 1 {
		bench.t.Fatalf("standing threads of crew %d: %+v, %v, want one", crew, threads, err)
	}
	return threads[0].ThreadID
}

func (bench *structureBench) present(thread int64, want ...int64) {
	bench.t.Helper()
	rows, err := bench.pool.Query(bench.ctx, `SELECT session_id FROM thread_participants WHERE thread_id = $1 AND session_id IS NOT NULL ORDER BY session_id`, thread)
	if err != nil {
		bench.t.Fatalf("list who is in thread %d: %v", thread, err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil || !slices.Equal(got, want) {
		bench.t.Errorf("thread %d holds sessions %v (%v), want %v", thread, got, err, want)
	}
}

func (bench *structureBench) say(thread int64, content string) int64 {
	bench.t.Helper()
	return bench.id(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content) VALUES ($1, $2, 'message', $3, $4) RETURNING id`,
		thread, bench.user, bench.gemini, content)
}

func (bench *structureBench) received(session, thread, want int64) {
	bench.t.Helper()
	if got, err := bench.messages().GetThreadReceiptUpto(bench.ctx, session, thread); err != nil || got != want {
		bench.t.Errorf("session %d received thread %d up to %d (%v), want %d", session, thread, got, err, want)
	}
}

func (bench *structureBench) joinedLines(thread int64, want int) {
	bench.t.Helper()
	if got := bench.id(`SELECT count(*) FROM messages WHERE thread_id = $1 AND event = 'joined'`, thread); got != int64(want) {
		bench.t.Errorf("thread %d says %d entries, want %d", thread, got, want)
	}
}

func (bench *structureBench) attachLaunch(crew int64, origin *int64, brief int64, code string) int64 {
	bench.t.Helper()
	installation := bench.id(`INSERT INTO installations (machine_id, tool, version) VALUES ($1, 'claude-code', '1.0.0')
		ON CONFLICT (machine_id, tool) DO UPDATE SET version = EXCLUDED.version RETURNING id`, bench.machine)
	action, err := bench.launches().CreateAction(bench.ctx, domain.Action{
		Type: domain.ActionTypeSessionSpawn, RequesterKind: domain.RequesterKindHuman, RequesterHandle: "alice", OriginThreadID: origin,
		TargetInstallationID: &installation,
		State:                domain.ActionStateRequested, RequestedAt: bench.now,
		Parameters: fmt.Appendf(nil, `{"machine_id":%d,"brief_message_id":%d}`, bench.machine, brief),
	})
	if err != nil {
		bench.t.Fatalf("create a launch: %v", err)
	}
	if _, err := bench.crews.ReserveSeat(bench.ctx, bench.user, crew, "desk", action.ID, domain.SeatPlacement{ByOwner: true}, bench.now); err != nil {
		bench.t.Fatalf("reserve a seat: %v", err)
	}
	launched, err := bench.sessionRepo().GetSessionByID(bench.ctx, bench.declare(code))
	if err != nil {
		bench.t.Fatalf("read session %s: %v", code, err)
	}
	launches := testorchestration.New(postgres.NewTxManager(bench.pool), bench.launches(), postgres.NewMachineRepo(bench.pool), bench.sessionRepo(), nil, nil, ports.RealClock{})
	if err := launches.AttachDeclaredSession(bench.ctx, bench.machine, launched, &action.ID); err != nil {
		bench.t.Fatalf("attach session %s: %v", code, err)
	}
	return launched.ID
}

func TestACrewOpensItsStandingThreadPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	plan, other := supportPlan("Greet"), supportPlan("Greet")
	other.Threads[0].Key = "rounds"
	day, rounds := bench.create(plan, nil), bench.create(other, nil)
	view, err := bench.service().Install(ctx, bench.owner(), structuresapp.CrewSetup{StructureID: day, Version: 1, Name: "Shop", Mode: domain.CrewObserves})
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	crew := view.Crews[0].ID
	thread := bench.standing(crew)

	origin, found, err := bench.crews.FindCrewThread(ctx, thread)
	want := domain.CrewThreadOrigin{
		ThreadID: thread, CrewID: crew, StructureID: day, Version: 1, Kind: domain.StructureObjectThread, Key: "daily",
		End: domain.PlanThreadEnd{Kind: domain.PlanThreadEndsNever}, IsKept: true,
	}
	if err != nil || !found || !reflect.DeepEqual(origin, want) {
		t.Errorf("origin = %+v, %v, %v, want %+v", origin, found, err, want)
	}
	opened, err := bench.messages().GetThread(ctx, thread)
	if err != nil || opened.Subject != "Day to day" || opened.Goal != "Follow the work of Shop" || opened.CreatedBy != 0 || opened.CreatedSession != nil ||
		opened.State != domain.ThreadStateOpen || opened.Access != domain.ThreadAccessInvitation || opened.ReservedTo != bench.user || opened.LastMessageID == nil {
		t.Errorf("thread = %+v, %v", opened, err)
	}
	var stored string
	if err := bench.pool.QueryRow(ctx, `SELECT subject FROM threads WHERE id = $1`, thread).Scan(&stored); err != nil || strings.Contains(stored, "Day") {
		t.Errorf("the stored subject shows %q, %v", stored, err)
	}
	if people := bench.id(`SELECT count(*) FROM thread_participants tp JOIN agents a ON a.id = tp.agent_id WHERE tp.thread_id = $1 AND a.agent_type = 'human' AND a.user_id = $2`, thread, bench.user); people != 1 {
		t.Errorf("the owner is there %d times", people)
	}
	if shown, err := bench.messaging().GetThread(ctx, bench.owner(), thread); err != nil || shown.CreatedByHandle != "" {
		t.Errorf("read by the owner: author %q, %v", shown.CreatedByHandle, err)
	}
	if page, err := bench.messaging().ListThreads(ctx, bench.owner(), messagingapp.ListThreadsInput{}); err != nil || len(page.Items) != 1 || page.Items[0].ID != thread {
		t.Errorf("listed for the owner: %+v, %v", page.Items, err)
	}

	seated := bench.declare("aaaaa")
	bench.hold(crew, "desk", seated)
	bench.present(thread, seated)
	bench.follow(crew, rounds)
	next := bench.standing(crew)
	if next == thread {
		t.Fatal("a new key keeps the former thread")
	}
	bench.present(next, seated)
	bench.present(thread, seated)
	if left, err := bench.messages().GetThread(ctx, thread); err != nil || left.ReservedTo != 0 || left.State != domain.ThreadStateClosed {
		t.Errorf("the thread out of the plan = %+v, %v", left, err)
	}
	bench.follow(crew, day)
	if again := bench.standing(crew); again == thread || again == next {
		t.Errorf("a key that comes back goes on in thread %d", again)
	}
	bench.remove(crew)
	if kept, err := bench.crews.ListStandingThreads(ctx, crew); err != nil || len(kept) != 0 {
		t.Errorf("a removed crew keeps %+v, %v", kept, err)
	}
	if opened, err := bench.crews.ListOpenCrewThreads(ctx, crew); err != nil || len(opened) != 0 {
		t.Errorf("the threads of a removed crew = %+v, %v, want created thread closed", opened, err)
	}
}

func TestEveryWayToASeatEntersItsStandingThreadPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew := bench.install(supportPlan(""), nil)
	thread := bench.standing(crew)
	before := bench.say(thread, "Before anyone")

	placed := bench.declare("aaaaa")
	bench.hold(crew, "desk", placed)
	bench.present(thread, placed)
	bench.received(placed, thread, before)
	bench.joinedLines(thread, 1)
	if err := bench.launches().EnterSeatThreads(ctx, placed, bench.now); err != nil {
		t.Fatalf("enter twice: %v", err)
	}
	bench.joinedLines(thread, 1)

	brief := bench.say(thread, "Answer the customers")
	bench.say(thread, "After the brief")
	briefed := bench.attachLaunch(crew, &thread, brief, "bbbbb")
	bench.present(thread, placed, briefed)
	bench.received(briefed, thread, brief-1)
	bench.joinedLines(thread, 2)
	elsewhere := bench.attachLaunch(crew, nil, 0, "ccccc")
	bench.present(thread, placed, briefed, elsewhere)
	bench.joinedLines(thread, 3)

	heir := bench.declare("ddddd")
	bench.handOver(placed, heir)
	bench.present(thread, briefed, elsewhere, heir)
	bench.received(heir, thread, before)
	pgExec(t, ctx, bench.pool, `DELETE FROM thread_participants WHERE thread_id = $1 AND session_id = $2`, thread, heir)
	bench.say(thread, "While nobody of the line was there")
	second := bench.declare("eeeee")
	bench.handOver(heir, second)
	bench.present(thread, briefed, elsewhere, second)
	bench.received(second, thread, before)

	bench.close(second, apiv3.SessionEndSessionLeft)
	bench.present(thread, briefed, elsewhere)
	back := bench.resume(second, "fffff", bench.now.Add(time.Minute))
	bench.present(thread, briefed, elsewhere, back)
	bench.received(back, thread, before)

	outside := bench.declare("ggggg")
	if err := bench.launches().EnterSeatThreads(ctx, outside, bench.now); err != nil {
		t.Errorf("a session without a seat: %v", err)
	}
	bench.present(thread, briefed, elsewhere, back)
}

func TestAStandingThreadIsNeverClosedByItselfPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	worker, later := postgres.NewWorkerRepo(bench.pool), time.Now().Add(time.Hour)
	for name, closes := range map[string]func(thread int64) (bool, error){
		"without activity": func(thread int64) (bool, error) { return worker.ColdCloseThread(ctx, thread, later, later) },
		"without an agent": func(thread int64) (bool, error) { return worker.CloseThreadNoAgent(ctx, thread, later) },
	} {
		crew := bench.install(supportPlan(""), nil)
		thread := bench.standing(crew)
		check := func(moment string, isKept bool) {
			t.Helper()
			due, err := worker.ListThreadsDueForColdClose(ctx, later)
			if err != nil {
				t.Fatalf("%s, %s: list what is cold: %v", name, moment, err)
			}
			isDue := false
			for _, cold := range due {
				isDue = isDue || cold.ID == thread
			}
			facts, err := worker.ListThreadPresenceFacts(ctx, thread)
			if err != nil || len(facts) != 1 {
				t.Fatalf("%s, %s: presence = %+v, %v", name, moment, facts, err)
			}
			if isDue == isKept || facts[0].Facts.IsKept != isKept {
				t.Errorf("%s, %s: cold %v, kept %v, want kept %v", name, moment, isDue, facts[0].Facts.IsKept, isKept)
			}
			if closed, err := closes(thread); err != nil || closed == isKept {
				t.Errorf("%s, %s: closed %v, %v", name, moment, closed, err)
			}
		}
		check("in the plan", true)
		pgExec(t, ctx, bench.pool, `UPDATE crew_threads SET linked_at = $2 WHERE thread_id = $1`, thread, bench.now)
		bench.remove(crew)
		check("out of the plan", false)
	}
}

func TestNoGuestEntersTheOwnersThreadPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew := bench.install(supportPlan(""), nil)
	thread := bench.standing(crew)
	session := bench.declare("aaaaa")
	bench.hold(crew, "desk", session)
	for name, actor := range map[string]domain.Actor{"the owner": bench.owner(), "an agent of the crew": bench.agent(session)} {
		var refusal *domain.Refusal
		if _, err := bench.content().CreateGateway(ctx, actor, thread, contentapp.CreateGatewayInput{Name: "Visitor"}); !errors.As(err, &refusal) || refusal.Code != apiv3.CodeOutOfScope {
			t.Errorf("%s opens the thread to a guest: %v, want a refusal", name, err)
		}
	}
	pgExec(t, ctx, bench.pool, `UPDATE crew_threads SET linked_at = $2 WHERE thread_id = $1`, thread, bench.now)
	bench.remove(crew)
	if _, err := bench.content().CreateGateway(ctx, bench.owner(), thread, contentapp.CreateGatewayInput{Name: "Visitor"}); err != nil {
		t.Errorf("a guest in a thread out of the plan: %v", err)
	}
}

func TestAPlanLetsInWhoItNamesPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew := bench.install(presentPlan(domain.PlanParticipant{Party: domain.PlanPartyOwner, Entry: domain.PlanParticipantPresent},
		domain.PlanParticipant{Party: domain.PlanPartySeat, Seat: "desk", Entry: domain.PlanParticipantMayEnter}), nil)
	thread := bench.daily(crew)
	named, unnamed, free := bench.declare("aaaaa"), bench.declare("bbbbb"), bench.declare("ccccc")
	bench.hold(crew, "desk", named)
	bench.hold(crew, "night", unnamed)
	bench.present(thread)
	stranger := bench.agent(free)
	stranger.UserID = bench.stranger
	enter := func(moment string, actor domain.Actor, code apiv3.RefusalCode) {
		t.Helper()
		_, err := bench.messaging().JoinThread(ctx, actor, thread, "to help")
		var refusal *domain.Refusal
		if (code == "") != (err == nil) || (err != nil && (!errors.As(err, &refusal) || refusal.Code != code)) {
			t.Errorf("%s: %v, want %q", moment, err, code)
		}
	}
	enter("a seat that the plan does not name", bench.agent(unnamed), apiv3.CodeNotParticipant)
	enter("an agent without a seat", bench.agent(free), apiv3.CodeNotParticipant)
	enter("another account", stranger, apiv3.CodeNotFound)
	if _, err := bench.service().SwitchMode(ctx, bench.owner(), crew, domain.CrewBlocks, ""); err != nil {
		t.Fatalf("block: %v", err)
	}
	enter("a seat that the plan names", bench.agent(named), "")
	bench.present(thread, named)

	open := supportPlan("")
	open.Threads[0].Participants = append(open.Threads[0].Participants, domain.PlanParticipant{Party: domain.PlanPartyOwnerAgents, Entry: domain.PlanParticipantMayEnter})
	thread = bench.standing(bench.install(open, nil))
	enter("another agent of the owner", bench.agent(free), "")
	enter("another account again", stranger, apiv3.CodeNotFound)
	bench.present(thread, free)
}

func TestNobodyBecomesTheAuthorOfAStandingThreadPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew := bench.install(supportPlan(""), nil)
	thread := bench.standing(crew)
	leaver, ended, relayed, heir := bench.declare("aaaaa"), bench.declare("bbbbb"), bench.declare("ccccc"), bench.declare("ddddd")
	for _, session := range []int64{leaver, ended, relayed} {
		bench.hold(crew, "desk", session)
	}
	authorless := func(moment string, present ...int64) {
		t.Helper()
		bench.present(thread, present...)
		if authors := bench.id(`SELECT (SELECT count(*) FROM threads WHERE id = $1 AND created_by IS NOT NULL) + (SELECT count(*) FROM thread_participants WHERE thread_id = $1 AND role = 'creator')`, thread); authors != 0 {
			t.Errorf("%s: the thread has an author", moment)
		}
	}
	authorless("once seated", leaver, ended, relayed)
	if left, err := bench.messaging().LeaveThread(ctx, bench.agent(leaver), thread, "", true); err != nil || left.CreatorPassedTo != "" {
		t.Fatalf("leave: %+v, %v", left, err)
	}
	authorless("after a departure", ended, relayed)
	bench.close(ended, apiv3.SessionEndStopRequested)
	authorless("after an end of session", relayed)
	bench.handOver(relayed, heir)
	authorless("after a handoff", heir)
}

func TestAWakeupWithoutAuthorRingsAndRespectsThePausePG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew := bench.install(supportPlan(""), nil)
	thread, due := bench.standing(crew), bench.now.Add(time.Hour)
	set, err := bench.messages().CreateWakeup(ctx, domain.Wakeup{ThreadID: thread, Body: "Look at the day", FirstFireAt: due, EndsAt: &due, NextFireAt: &due, SetAt: bench.now})
	if err != nil {
		t.Fatalf("set a wake-up without an author: %v", err)
	}
	pgExec(t, ctx, bench.pool, `INSERT INTO crew_wakeups (wakeup_id, crew_id, structure_id, version_number, plan_object, plan_key, plan_constraint)
		SELECT $1, crew_id, structure_id, version_number, 'thread', plan_key, 'wakeups' FROM crew_threads WHERE thread_id = $2`, set.ID, thread)
	if listed, err := bench.messages().ListWakeups(ctx, thread, true); err != nil || len(listed) != 1 || listed[0].SetByAgent != 0 || listed[0].Body != "Look at the day" {
		t.Errorf("listed = %+v, %v", listed, err)
	}
	worker := postgres.NewWorkerRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, bench.ring)
	ui, paused, resumed := postgres.NewUIRepo(bench.pool), true, false
	for _, isPaused := range []bool{false, true} {
		if isPaused {
			if err := ui.UpdateAutoHandoffSettings(ctx, bench.user, uiports.UIAutoHandoffSettingsUpdate{WakeupsPaused: &paused}); err != nil {
				t.Fatalf("pause: %v", err)
			}
		}
		claimed, err := worker.ClaimDueWakeups(ctx, due, 10)
		if err != nil || (len(claimed) == 1) == isPaused || (len(claimed) == 1 && (claimed[0].ID != set.ID || claimed[0].SetByAgent != 0 || claimed[0].SetByHandle != "")) {
			t.Errorf("paused %v: due = %+v, %v", isPaused, claimed, err)
		}
		if planned, err := bench.sessionRepo().ListPulseScheduledWakeups(ctx, bench.owner(), []int64{thread}); err != nil || len(planned) != 1 || planned[0].Paused != isPaused || planned[0].SetByName != "" {
			t.Errorf("paused %v: planned = %+v, %v", isPaused, planned, err)
		}
	}
	var overdue []domain.PausedWakeup
	if err := ui.UpdateAutoHandoffSettingsWithWakeupResumeTx(ctx, bench.user, false, uiports.UIAutoHandoffSettingsUpdate{WakeupsPaused: &resumed}, due,
		func(late []domain.PausedWakeup) []domain.WakeupResumeAction { overdue = late; return nil }); err != nil || len(overdue) != 1 || overdue[0].ID != set.ID {
		t.Errorf("overdue at the end of the pause = %+v, %v", overdue, err)
	}
	pgExec(t, ctx, bench.pool, `UPDATE threads SET state = 'closed', closed_at = $2 WHERE id = $1`, thread, due)
	if closed, err := worker.ListWakeupsOnClosedThreads(ctx); err != nil || len(closed) != 1 || closed[0].ID != set.ID {
		t.Errorf("on a closed thread = %+v, %v", closed, err)
	}
}
