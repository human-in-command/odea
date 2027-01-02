package postgres_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	messagingapp "odea/server/internal/app/messaging"
	structuresapp "odea/server/internal/app/structures"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type freedBench struct {
	*structureBench
	crew, host, daily, orders int64
}

func newFreedBench(t *testing.T) (context.Context, *freedBench) {
	t.Helper()
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	plan := supportPlan("")
	plan.Threads[0].Documents = nil
	second := plan.Threads[0]
	second.Key, second.Name = "orders", "Orders"
	plan.Threads = append(plan.Threads, second)
	freed := &freedBench{structureBench: bench, crew: bench.install(plan, nil), host: bench.declare("hhhhh")}
	bench.seat(freed.crew, freed.host)
	threads, err := bench.crews.ListStandingThreads(ctx, freed.crew)
	if err != nil || len(threads) != 2 {
		t.Fatalf("standing threads: %+v, %v", threads, err)
	}
	for _, thread := range threads {
		if thread.Key == "orders" {
			freed.orders = thread.ThreadID
		} else {
			freed.daily = thread.ThreadID
		}
	}
	return ctx, freed
}

func (freed *freedBench) invite(thread int64, code string) {
	freed.t.Helper()
	if _, err := freed.messaging().InviteParticipant(freed.ctx, freed.agent(freed.host), messagingapp.InviteParticipantInput{
		ThreadID: thread, AgentRef: "web-claude@laptop#" + code, Reason: "to help",
	}); err != nil {
		freed.t.Fatalf("invite %s in thread %d: %v", code, thread, err)
	}
}

func (freed *freedBench) place(session int64) {
	freed.t.Helper()
	freed.placeIn(freed.crew, session)
}

func (freed *freedBench) placeIn(crew, session int64) {
	freed.t.Helper()
	if _, err := freed.service().Place(freed.ctx, freed.owner(), crew, "desk", session); err != nil {
		freed.t.Fatalf("place session %d in crew %d: %v", session, crew, err)
	}
}

func (freed *freedBench) release(crew, session int64) {
	freed.t.Helper()
	if _, err := freed.service().Free(freed.ctx, freed.owner(), crew, "desk", session); err != nil {
		freed.t.Fatalf("free session %d from crew %d: %v", session, crew, err)
	}
}

func (freed *freedBench) followedBy(message, want int64) {
	freed.t.Helper()
	if crew := freed.id(`SELECT COALESCE(max(wait.crew_id), 0) FROM seat_waits wait JOIN request_statuses rs ON rs.id = wait.request_status_id WHERE rs.message_id = $1`, message); crew != want {
		freed.t.Errorf("request %d is followed by crew %d, want %d", message, crew, want)
	}
}

func (freed *freedBench) free(session int64) {
	freed.t.Helper()
	freed.release(freed.crew, session)
	freed.open(freed.crew, freed.host)
}

func TestTheFreedSessionStaysOnlyWhereItWasInvitedPG(t *testing.T) {
	_, bench := newFreedBench(t)
	invited := bench.declare("aaaaa")
	bench.invite(bench.daily, "aaaaa")
	bench.place(invited)
	bench.present(bench.orders, bench.host, invited)
	bench.free(invited)
	bench.present(bench.daily, bench.host, invited)
	bench.present(bench.orders, bench.host)
}

func TestAFreedSessionStaysInALinkedThreadItWasAlreadyInPG(t *testing.T) {
	ctx, links := newLinkBench(t, ownerThere, deskThere)
	early, late := links.declare("aaaaa"), links.declare("ccccc")
	links.join(early, time.Now().Add(-time.Minute))
	links.hold(links.crew, "desk", early)
	links.link()
	links.hold(links.crew, "desk", late)
	links.present(links.thread, early, late)
	for session, want := range map[int64]bool{early: true, late: false} {
		threads, err := links.crews.ListSeatStandingThreads(ctx, links.crew, session)
		linked := slices.IndexFunc(threads, func(thread domain.SeatStandingThread) bool { return thread.ThreadID == links.thread })
		if err != nil || linked < 0 || threads[linked].WasThereBeforeLink != want {
			t.Errorf("session %d: threads = %+v, %v, want there before the link: %t", session, threads, err, want)
		}
	}
	freed := &freedBench{structureBench: links.structureBench, crew: links.crew}
	freed.release(links.crew, early)
	links.present(links.thread, early, late)
	freed.release(links.crew, late)
	links.present(links.thread, early)
}

func TestAnInvitationFollowsTheSuccessorPG(t *testing.T) {
	_, bench := newFreedBench(t)
	invited, successor := bench.declare("aaaaa"), bench.declare("bbbbb")
	bench.invite(bench.daily, "aaaaa")
	bench.place(invited)
	bench.handOver(invited, successor)
	bench.close(invited, apiv3.SessionEndHandoff)
	bench.free(invited)
	bench.present(bench.daily, bench.host, successor)
	bench.present(bench.orders, bench.host)
}

func TestWhoeverTheSeatOrALaunchBroughtInLeavesPG(t *testing.T) {
	ctx, bench := newFreedBench(t)
	seated, successor := bench.declare("aaaaa"), bench.declare("bbbbb")
	bench.place(seated)
	bench.handOver(seated, successor)
	bench.close(seated, apiv3.SessionEndHandoff)
	bench.free(successor)
	bench.present(bench.daily, bench.host)
	bench.present(bench.orders, bench.host)

	launched := bench.declare("ccccc")
	_, joined, err := domain.EncodeEventFields(domain.JoinedEvent{Actor: domain.SystemEventActor(), Cause: domain.JoinCauseLaunch, Participant: "web-claude@laptop#ccccc", SessionID: launched})
	if err != nil {
		t.Fatalf("encode the entry: %v", err)
	}
	if _, _, err := bench.launches().AutoJoinSpawnedSession(ctx, bench.daily, bench.claude, launched, &bench.claude, 0, "joined", joined, bench.now); err != nil {
		t.Fatalf("launch in the thread: %v", err)
	}
	bench.place(launched)
	bench.free(launched)
	bench.present(bench.daily, bench.host)
}

func TestAnExitCancelsTheInvitationPG(t *testing.T) {
	ctx, bench := newFreedBench(t)
	session := bench.declare("aaaaa")
	bench.invite(bench.daily, "aaaaa")
	if err := bench.crews.LeaveStandingThread(ctx, bench.daily, []int64{session}, time.Now()); err != nil {
		t.Fatalf("leave: %v", err)
	}
	bench.place(session)
	bench.present(bench.daily, bench.host, session)
	bench.free(session)
	bench.present(bench.daily, bench.host)
}

func TestTheRequestsOfTheCrewPassToAColleaguePG(t *testing.T) {
	ctx, bench := newFreedBench(t)
	session, outside := bench.declare("aaaaa"), bench.personal()
	bench.seat(bench.crew, session)
	side := bench.id(`INSERT INTO threads (subject, created_by, scope, owner_user_id) VALUES ('Invoice 12', $1, 'personal', $2) RETURNING id`, bench.gemini, bench.user)
	pgExec(t, ctx, bench.pool, `
		INSERT INTO crew_threads (thread_id, crew_id, structure_id, version_number, plan_object, plan_key, opened_by_seat)
		SELECT $1, id, structure_id, version_number, 'template', 'invoice', 'desk' FROM crews WHERE id = $2`, side, bench.crew)
	pgExec(t, ctx, bench.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at) VALUES ($1, $2, $3, 'member', $4)`,
		side, bench.claude, session, bench.now)
	standing, temporary, elsewhere := bench.asked(bench.daily, nil, session), bench.asked(side, nil, session), bench.asked(outside, nil, session)
	if reminded := bench.followWaits(bench.now.Add(2 * time.Hour)); reminded != 3 {
		t.Errorf("reminded = %d, want the three requests of the seat", reminded)
	}

	bench.free(session)
	bench.openAt("a standing thread", standing, bench.host, true)
	bench.openAt("a temporary thread of the crew", temporary, bench.host, true)
	bench.openAt("a thread outside the crew", elsewhere, session, true)
	bench.present(bench.daily, bench.host)
	bench.present(side, bench.host, session)
	bench.followedBy(elsewhere, 0)
	bench.told(session, 3+2+1)
}

func TestAFreedSeatWakesOnlyTheColleagueThatReceivesPG(t *testing.T) {
	_, bench := newFreedBench(t)
	session, receiver, busy := bench.declare("aaaaa"), bench.declare("bbbbb"), bench.declare("ccccc")
	for _, seated := range []int64{session, receiver, busy} {
		bench.seat(bench.crew, seated)
	}
	message := bench.asked(bench.daily, nil, session)
	bench.asked(bench.daily, nil, bench.host)
	kept := bench.asked(bench.daily, nil, busy)
	handoff := bench.sleep(receiver)
	bench.sleep(busy)
	bench.wakesDue("nothing passed yet")

	bench.release(bench.crew, session)
	bench.openAt("the sleeping colleague receives it", message, receiver, true)
	bench.openAt("the other one keeps its own", kept, busy, true)
	bench.wakesDue("only the one that receives", domain.SeatWake{ThreadID: bench.daily, SessionID: receiver})
	bench.wakesDue("only once")

	woken := bench.declare("fffff")
	pgExec(t, bench.ctx, bench.pool, `UPDATE handoffs SET state = 'launch', due_at = $2 WHERE id = $1`, handoff, bench.now.Add(time.Hour))
	bench.attach(handoff, receiver, woken)
	bench.told(woken, 1)
}

func newLoneDesk(t *testing.T) (*freedBench, int64) {
	t.Helper()
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	lone := &freedBench{structureBench: bench, crew: bench.install(ledPlan(true), nil)}
	threads, err := bench.crews.ListStandingThreads(ctx, lone.crew)
	if err != nil || len(threads) != 1 {
		t.Fatalf("standing threads: %+v, %v", threads, err)
	}
	lone.daily = threads[0].ThreadID
	session := bench.declare("aaaaa")
	lone.place(session)
	pgExec(t, ctx, bench.pool, `UPDATE seat_holds SET started_at = $2 WHERE crew_id = $1`, lone.crew, bench.now)
	return lone, session
}

func TestWithNobodyElseTheRequestsStayWithTheDelayOfTheSeatPG(t *testing.T) {
	bench, session := newLoneDesk(t)
	message := bench.asked(bench.daily, nil, session)
	bench.release(bench.crew, session)
	bench.openAt("nobody takes it", message, session, true)
	bench.present(bench.daily, session)
	for _, step := range []struct {
		after time.Duration
		done  int
	}{{time.Hour, 0}, {2 * time.Hour, 1}, {3 * time.Hour, 0}} {
		if done := bench.followWaits(bench.now.Add(step.after)); done != step.done {
			t.Errorf("%s after the request: %d followed, want %d", step.after, done, step.done)
		}
	}
	bench.openAt("still hers once reminded", message, session, true)
	bench.told(session, 1+1+1)
}

func TestAKeptRequestGoesToTheOwnerOnceItsSessionEndsPG(t *testing.T) {
	bench, session := newLoneDesk(t)
	fromAgent, fromOwner := bench.asked(bench.daily, nil, session), bench.ownerAsked(bench.daily, session)
	unread := bench.shared()
	pgExec(t, bench.ctx, bench.pool, `
		INSERT INTO crew_threads (thread_id, crew_id, structure_id, version_number, plan_object, plan_key, opened_by_seat)
		SELECT $1, id, structure_id, version_number, 'template', 'invoice', 'desk' FROM crews WHERE id = $2`, unread, bench.crew)
	unseen := bench.asked(unread, nil, session)
	bench.release(bench.crew, session)
	if followed := bench.followWaits(bench.now.Add(time.Minute)); followed != 0 {
		t.Errorf("followed = %d while the freed session lives", followed)
	}
	bench.close(session, apiv3.SessionEndStopRequested)
	for _, message := range []int64{fromAgent, fromOwner, unseen} {
		bench.openAt("the end closes nothing", message, session, true)
	}
	for turn, want := range []int{2, 0} {
		if followed := bench.followWaits(bench.now.Add(time.Duration(turn+2) * time.Minute)); followed != want {
			t.Errorf("turn %d: followed = %d, want %d", turn, followed, want)
		}
	}
	bench.openAt("an agent asked, and the owner reads the thread", fromAgent, 0, true)
	bench.openAt("the owner asked", fromOwner, session, true)
	bench.openAt("the owner does not read the thread", unseen, session, true)
	if left := bench.leftRequests(bench.crew); len(left) != 2 || left[0].MessageID != fromOwner || left[1].MessageID != unseen {
		t.Errorf("left requests = %+v, want the two that wait for the seat", left)
	}
}

func TestWhoeverTakesTheSeatLaterTakesItsRequestsPG(t *testing.T) {
	bench, session := newLoneDesk(t)
	next := bench.declare("bbbbb")
	message, ownQuestion := bench.asked(bench.daily, nil, session), bench.asked(bench.daily, next, session)
	bench.release(bench.crew, session)
	bench.place(next)
	if followed := bench.followWaits(bench.now.Add(time.Hour)); followed != 1 {
		t.Errorf("followed = %d, want the one request that passes", followed)
	}
	bench.openAt("the request passes", message, next, true)
	bench.openAt("nobody answers its own question", ownQuestion, session, true)
	bench.present(bench.daily, session, next)
	bench.told(session, 1+1+1)
}

func TestAnotherCrewLeavesAKeptRequestToItsSeatPG(t *testing.T) {
	for _, isReminded := range []bool{false, true} {
		bench, session := newLoneDesk(t)
		other := bench.install(ledPlan(true), nil)
		message := bench.asked(bench.daily, nil, session)
		bench.release(bench.crew, session)
		bench.placeIn(other, session)
		now := bench.now.Add(time.Minute)
		if isReminded {
			now = time.Now().Add(3 * time.Hour)
			if followed := bench.followWaits(now); followed != 1 {
				t.Errorf("followed = %d, want one reminder, for the seat that was freed", followed)
			}
		}
		bench.followedBy(message, bench.crew)
		bench.release(other, session)
		bench.followedBy(message, bench.crew)
		next := bench.declare("bbbbb")
		bench.place(next)
		if followed := bench.followWaits(now.Add(time.Minute)); followed != 1 {
			t.Errorf("reminded %t: followed = %d once the seat is taken again", isReminded, followed)
		}
		bench.openAt("whoever takes the first seat", message, next, true)
	}
}

func TestAnotherCrewFollowsARequestWhoseSeatIsGonePG(t *testing.T) {
	for name, tc := range map[string]struct {
		leave    func(bench *freedBench)
		followed int
	}{
		"the seat left the structure": {func(bench *freedBench) {
			next := bench.create(ledPlan(false), nil)
			if _, err := bench.service().Replace(bench.ctx, bench.owner(), bench.crew, next, 1, structuresapp.Decision{IsAppliedNow: true}); err != nil {
				bench.t.Fatalf("replace the structure: %v", err)
			}
		}, 2},
		"the crew was removed": {func(bench *freedBench) {
			pgExec(bench.t, bench.ctx, bench.pool, `UPDATE crews SET removed_at = $2 WHERE id = $1`, bench.crew, bench.now)
		}, 1},
	} {
		t.Run(name, func(t *testing.T) {
			bench, session := newLoneDesk(t)
			other := bench.install(ledPlan(true), nil)
			message := bench.asked(bench.daily, nil, session)
			bench.release(bench.crew, session)
			tc.leave(bench)
			bench.placeIn(other, session)
			if followed := bench.followWaits(time.Now().Add(3 * time.Hour)); followed != tc.followed {
				t.Errorf("followed = %d, want %d", followed, tc.followed)
			}
			bench.followedBy(message, other)
			bench.openAt("still hers", message, session, true)
		})
	}
}

func TestARemovalCancelsTheInvitationPG(t *testing.T) {
	ctx, bench := newFreedBench(t)
	session := bench.declare("aaaaa")
	bench.invite(bench.daily, "aaaaa")
	if _, err := bench.messaging().RemoveParticipant(ctx, bench.owner(), bench.daily, "web-claude@laptop#aaaaa"); err != nil {
		t.Fatalf("remove: %v", err)
	}
	bench.present(bench.daily, bench.host)
	pgExec(t, ctx, bench.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at) VALUES ($1, $2, $3, 'member', $4)`,
		bench.daily, bench.claude, session, bench.now)
	bench.seat(bench.crew, session)
	bench.free(session)
	bench.present(bench.daily, bench.host)
}

func TestASleepingSessionIsFreedAndToldPG(t *testing.T) {
	ctx, bench := newFreedBench(t)
	sleeper := bench.declare("aaaaa")
	hold := bench.seat(bench.crew, sleeper)
	bench.id(`UPDATE sessions SET role = 'Reception' WHERE id = $1 RETURNING id`, sleeper)
	bench.pending(sleeper, domain.HandoffStateHibernated)
	bench.close(sleeper, apiv3.SessionEndHibernated)
	occupants, err := bench.crews.ListSeatOccupants(ctx, []int64{bench.crew})
	if err != nil || len(occupants) != 2 {
		t.Fatalf("occupants = %+v, %v", occupants, err)
	}
	if host := occupants[0]; host.SessionID != bench.host || host.DisplayName != "hhhhh" || host.IsAsleep || host.EndedAt != nil {
		t.Errorf("host = %+v", host)
	}
	if asleep := occupants[1]; asleep.SessionID != sleeper || asleep.Seat != "desk" || asleep.DisplayName != "Reception" || asleep.Code != "aaaaa" || asleep.Repo != "web" ||
		asleep.Machine != "laptop" || !asleep.IsAsleep || asleep.EndedAt == nil {
		t.Errorf("sleeper = %+v", asleep)
	}
	bench.free(sleeper)
	bench.ended(bench.crew, hold, domain.SeatHoldFreedByOwner)
	bench.told(sleeper, 1)
}

func TestASessionAlreadyStoppingIsNotFreedPG(t *testing.T) {
	ctx, bench := newFreedBench(t)
	if err := bench.crews.StopSeat(ctx, bench.crew, "desk", "", bench.now); err != nil {
		t.Fatalf("stop the seat: %v", err)
	}
	if occupants, err := bench.crews.ListSeatOccupants(ctx, []int64{bench.crew}); err != nil || len(occupants) != 0 {
		t.Errorf("occupants = %+v, %v", occupants, err)
	}
	occupancy := func(session int64) (read domain.SeatOccupancy, err error) {
		err = postgres.NewTxManager(bench.pool).WithinTx(ctx, func(txCtx context.Context) error {
			read, err = bench.crews.LockSeatOccupancy(txCtx, bench.crew, session)
			return err
		})
		return read, err
	}
	if read, err := occupancy(bench.host); err != nil || !read.IsStopping || read.SessionID != bench.host {
		t.Errorf("occupancy = %+v, %v", read, err)
	}
	if _, err := occupancy(bench.declare("aaaaa")); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("a session without a seat: %v", err)
	}
}
