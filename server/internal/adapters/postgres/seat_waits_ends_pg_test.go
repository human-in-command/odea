package postgres_test

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	structuresapp "odea/server/internal/app/structures"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

func (bench *structureBench) wakesDue(name string, want ...domain.SeatWake) {
	bench.t.Helper()
	if due, err := bench.crews.ClaimSeatWakes(bench.ctx); err != nil || !slices.Equal(due, want) {
		bench.t.Errorf("%s: wakes = %+v, %v, want %+v", name, due, err, want)
	}
}

func (bench *structureBench) sleep(session int64) int64 {
	bench.t.Helper()
	handoff := bench.pending(session, string(domain.HandoffStateHibernated))
	bench.close(session, apiv3.SessionEndHibernated)
	return handoff
}

func TestARemovedCrewSettlesWhatNobodyHoldsPG(t *testing.T) {
	_, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew := bench.install(ledPlan(true), nil)
	gone, alive, asker := bench.declare("bbbbb"), bench.declare("ccccc"), bench.declare("ddddd")
	bench.hold(crew, "desk", gone)
	unread := bench.shared()
	read := bench.id(`INSERT INTO threads (subject, created_by, scope, team_id) SELECT 'Order', created_by, scope, team_id FROM threads WHERE id = $1 RETURNING id`, unread)
	own := bench.id(`INSERT INTO threads (subject, created_by, scope, owner_user_id) VALUES ('Stock', $1, 'personal', $2) RETURNING id`, bench.gemini, bench.user)
	toOwner, closed, fromOwner := bench.asked(read, asker, gone), bench.asked(unread, asker, gone), bench.ownerAsked(own, gone)
	bench.close(gone, apiv3.SessionEndStopRequested)
	for name, message := range map[string]int64{"read by the owner": toOwner, "unread by the owner": closed, "of the owner": fromOwner} {
		bench.openAt(name+", kept while the crew works", message, gone, true)
	}
	pgExec(t, bench.ctx, bench.pool, `INSERT INTO thread_participants (thread_id, agent_id, role, joined_at)
		SELECT $1, id, 'member', $3 FROM agents WHERE user_id = $2 AND agent_type = 'human'`, read, bench.user, bench.now)
	bench.hold(crew, "desk", alive)
	held := bench.asked(own, nil, alive)
	bench.remove(crew)
	before := bench.id(`SELECT count(*) FROM breadcrumbs WHERE to_session = $1`, asker)
	for turn, want := range []int{3, 0} {
		if followed := bench.followWaits(bench.now.Add(time.Duration(turn+1) * 40 * time.Hour)); followed != want {
			t.Errorf("turn %d: %d followed, want %d", turn, followed, want)
		}
	}
	bench.openAt("an agent asked, and the owner reads the thread", toOwner, 0, true)
	bench.openAt("an agent asked, and the owner does not read the thread", closed, gone, false)
	bench.openAt("the owner asked", fromOwner, gone, false)
	bench.openAt("a living session keeps its request", held, alive, true)
	bench.closedLines(read, 0)
	bench.closedLines(unread, 1)
	bench.closedLines(own, 1)
	bench.told(asker, int(before)+2)
}

func TestAnUnreadablePlanStopsNoEndPG(t *testing.T) {
	for _, isRevoked := range []bool{true, false} {
		ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
		crew := bench.install(ledPlan(true), nil)
		desk := bench.declare("bbbbb")
		bench.hold(crew, "desk", desk)
		message := bench.asked(bench.personal(), nil, desk)
		pgExec(t, ctx, bench.pool, `INSERT INTO machine_tokens (machine_id, token_hash, issued_at, issued_via) VALUES ($1, repeat('a', 64), now(), 'bootstrap')`, bench.machine)
		pgExec(t, ctx, bench.pool, `UPDATE structure_versions SET content_key_id = 'lost'`)
		if _, _, err := postgres.NewStructureObservationRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, bench.ring).ReadCrewWork(ctx, crew, domain.AskedGesture{}); err == nil {
			t.Fatal("the plan is still readable")
		}
		if isRevoked {
			console := postgres.NewUIRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, bench.ring)
			if _, err := console.RevokeMachine(ctx, bench.machine, bench.now, "alice", "lost"); err != nil {
				t.Fatalf("revoke the machine: %v", err)
			}
			if valid := bench.id(`SELECT count(*) FROM machine_tokens WHERE machine_id = $1 AND revoked_at IS NULL`, bench.machine); valid != 0 {
				t.Errorf("%d tokens are still valid", valid)
			}
		} else {
			bench.close(desk, apiv3.SessionEndStopRequested)
		}
		if alive := bench.id(`SELECT count(*) FROM sessions WHERE id = $1 AND ended_at IS NULL`, desk); alive != 0 {
			t.Errorf("revoked %t: the session did not end", isRevoked)
		}
		if taken := bench.id(`SELECT count(*) FROM seat_holds WHERE crew_id = $1 AND ended_at IS NULL`, crew); taken != 0 {
			t.Errorf("revoked %t: the seat is still taken", isRevoked)
		}
		bench.openAt("as for a session without a seat", message, desk, isRevoked)
	}
}

func TestARecipientThatLeftDidNotAnswerPG(t *testing.T) {
	_, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew := bench.install(ledPlan(true), nil)
	desk, asker, other := bench.declare("bbbbb"), bench.declare("ddddd"), bench.declare("eeeee")
	bench.hold(crew, "desk", desk)
	thread := bench.shared()
	left, answered := bench.asked(thread, asker, desk), bench.asked(thread, asker, desk)
	bench.id(`INSERT INTO request_statuses (message_id, agent_id, session_id, left_at, done_at, result) VALUES ($1, $2, $3, $4, $4, 'left') RETURNING id`, left, bench.claude, other, bench.now)
	bench.id(`INSERT INTO request_statuses (message_id, agent_id, session_id, done_at, result) VALUES ($1, $2, $3, $4, 'done') RETURNING id`, answered, bench.claude, other, bench.now)
	if err := bench.crews.StopSeat(bench.ctx, crew, "desk", "lead", bench.now); err != nil {
		t.Fatalf("stop the seat: %v", err)
	}
	bench.close(desk, apiv3.SessionEndStopRequested)
	bench.openAt("the other recipient left", left, desk, false)
	bench.openAt("the other recipient answered", answered, desk, false)
	bench.closedLines(thread, 1)
}

func TestASleepingColleagueIsWokenForTheRequestItReceivesPG(t *testing.T) {
	_, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew := bench.install(ledPlan(true), nil)
	lead, first, second := bench.declare("aaaaa"), bench.declare("bbbbb"), bench.declare("ccccc")
	bench.hold(crew, "lead", lead)
	bench.hold(crew, "desk", first)
	bench.hold(crew, "desk", second)
	thread := bench.personal()
	pgExec(t, bench.ctx, bench.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at) VALUES ($1, $2, $3, 'member', $4)`, thread, bench.claude, lead, bench.now)
	message := bench.asked(thread, nil, first)
	bench.sleep(lead)
	handoff := bench.sleep(second)
	bench.wakesDue("nothing passed yet")
	bench.close(first, apiv3.SessionEndStopRequested)
	bench.openAt("the sleeping colleague receives it", message, second, true)
	bench.told(second, 1)
	bench.wakesDue("only the one that receives", domain.SeatWake{ThreadID: thread, SessionID: second})
	bench.wakesDue("only once")

	woken := bench.declare("fffff")
	pgExec(t, bench.ctx, bench.pool, `UPDATE handoffs SET state = 'launch', due_at = $2 WHERE id = $1`, handoff, bench.now.Add(time.Hour))
	bench.attach(handoff, second, woken)
	bench.told(woken, 1)
}

func TestTheFollowUpIsTheSameInBothModesPG(t *testing.T) {
	for _, mode := range []domain.CrewMode{domain.CrewObserves, domain.CrewBlocks} {
		_, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
		crew := bench.install(ledPlan(true), nil)
		pgExec(t, bench.ctx, bench.pool, `UPDATE crews SET mode = $2 WHERE id = $1`, crew, string(mode))
		lead, desk := bench.declare("aaaaa"), bench.declare("bbbbb")
		bench.hold(crew, "lead", lead)
		bench.hold(crew, "desk", desk)
		thread := bench.personal()
		message := bench.asked(thread, nil, desk)
		bench.sleep(desk)
		if followed := bench.followWaits(bench.now.Add(2 * time.Hour)); followed != 1 {
			t.Errorf("%s: %d followed, want the reminder", mode, followed)
		}
		bench.told(desk, 1)
		pgExec(t, bench.ctx, bench.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
			VALUES ($1, $2, $3, 'member', $4) ON CONFLICT DO NOTHING`, thread, bench.claude, desk, bench.now)
		bench.wakesDue("the reminder wakes its holder", domain.SeatWake{ThreadID: thread, SessionID: desk})
		passedAt := bench.now.Add(4 * time.Hour)
		if followed := bench.followWaits(passedAt); followed != 1 {
			t.Errorf("%s: %d followed, want the seat above", mode, followed)
		}
		bench.openAt("the wake failed: it goes up after its delay", message, lead, true)
		facts, err := bench.crews.ReadAttentionFacts(bench.ctx, bench.user, crew, passedAt)
		if err != nil || len(facts.Requests) != 1 || !facts.Requests[0].At.Equal(passedAt) {
			t.Errorf("%s: requests = %+v, %v, want one that counts from its pass", mode, facts.Requests, err)
		}
		bench.wakesDue("the lead is awake")
	}
}

type seatWakeEventBus struct {
	events []ports.Event
}

func (bus *seatWakeEventBus) Publish(_ context.Context, _ string, event ports.Event) error {
	bus.events = append(bus.events, event)
	return nil
}

func (bus *seatWakeEventBus) Subscribe(context.Context, ...string) (ports.Subscription, error) {
	return nil, nil
}

func TestARequestHandedToTheOwnerOnSessionEndRefreshesTheirScreenPG(t *testing.T) {
	_, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew := bench.install(ledPlan(true), nil)
	desk := bench.declare("bbbbb")
	bench.hold(crew, "desk", desk)
	thread := bench.personal()
	message := bench.asked(thread, nil, desk)

	bench.close(desk, apiv3.SessionEndStopRequested)
	bench.openAt("handed to the owner", message, 0, true)

	works := postgres.NewStructureObservationRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, bench.ring)
	deskAgreements := structuresapp.NewAgreementDesk(postgres.NewTxManager(bench.pool), structuresapp.AgreementStores{
		Agreements: bench.crews, Waits: bench.crews, Relays: bench.crews, Works: works, Crews: bench.crews, Locks: bench.crews, Seats: bench.crews, Callers: bench.crews,
	}, fixedClock{bench.now}, slog.New(slog.DiscardHandler))
	bus := &seatWakeEventBus{}
	follower := structuresapp.NewSeatFollower(bench.crews, works, deskAgreements, bus, fixedClock{bench.now})
	follower.SetSleeperWaker(bench.crews, nil)

	if _, err := follower.FollowSeatWaits(bench.ctx); err != nil {
		t.Fatalf("first follow tick: %v", err)
	}
	if _, err := follower.FollowSeatWaits(bench.ctx); err != nil {
		t.Fatalf("second follow tick: %v", err)
	}
	ownerChannel := fmt.Sprintf("user_%d", bench.user)
	if len(bus.events) != 2 || bus.events[0].Channel != ownerChannel || bus.events[0].Type != "message_created" ||
		bus.events[1].Channel != ownerChannel || bus.events[1].Type != "request_created" {
		t.Fatalf("events = %+v, want message_created and request_created once on %s", bus.events, ownerChannel)
	}
	var reqEvent domain.LiveRequestCreated
	if err := json.Unmarshal(bus.events[1].Payload, &reqEvent); err != nil || reqEvent.ThreadID != thread || reqEvent.MessageID != message || reqEvent.Kind != domain.MessageKindRequest {
		t.Errorf("request_created payload = %s (%v), want thread %d message %d", bus.events[1].Payload, err, thread, message)
	}

	lead := bench.declare("ccccc")
	bench.hold(crew, "lead", lead)
	escalated := bench.asked(thread, nil, lead)
	bus.events = nil
	later := func(after time.Duration) {
		t.Helper()
		stepFollower := structuresapp.NewSeatFollower(bench.crews, works, deskAgreements, bus, fixedClock{bench.now.Add(after)})
		stepFollower.SetSleeperWaker(bench.crews, nil)
		if _, err := stepFollower.FollowSeatWaits(bench.ctx); err != nil {
			t.Fatalf("follow at +%v: %v", after, err)
		}
	}
	later(2 * time.Hour)
	later(4 * time.Hour)
	bench.openAt("escalated to owner", escalated, 0, true)
	if len(bus.events) != 2 || bus.events[0].Type != "message_created" || bus.events[1].Type != "request_created" {
		t.Errorf("timeout escalation events = %+v, want 2 events once", bus.events)
	}
}
