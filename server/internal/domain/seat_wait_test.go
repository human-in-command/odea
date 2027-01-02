package domain

import (
	"slices"
	"testing"
	"time"
)

var seatWaitStart = time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)

func waitPlan() StructurePlan {
	seat := func(key, above SeatKey) Seat {
		return Seat{Key: key, Name: string(key), Above: above, HeldBy: PlanCount{AtMost: 2}, AnswerWithin: SeatAnswerWithinDefault}
	}
	return StructurePlan{Seats: []Seat{seat("lead", ""), seat("office", "lead"), seat("billing", "office")}}
}

func waitSession(lineage int64, seat SeatKey) CrewSession {
	return CrewSession{Lineage: lineage, Seat: seat, CanAnswer: true}
}

func waitSituation(sessions ...CrewSession) CrewSituation {
	return CrewSituation{Plan: waitPlan(), Owner: 1, Sessions: sessions}
}

func waitRequester(lineage int64, seat SeatKey) CrewMember {
	return CrewMember{Party: PlanPartySeat, Seat: seat, Lineage: lineage}
}

func TestASeatIsRemindedAfterItsDelayThenItsRequestMovesUp(t *testing.T) {
	t.Parallel()
	hour := func(hours float64) time.Time { return seatWaitStart.Add(time.Duration(hours * float64(time.Hour))) }
	asked := SeatWait{Seat: "billing", AskedAt: seatWaitStart}
	reminded := SeatWait{Seat: "billing", AskedAt: seatWaitStart, RemindedAt: hour(2)}
	announced := SeatWait{Seat: "billing", AskedAt: seatWaitStart, AnnouncedUntil: hour(5)}
	announcedLate := SeatWait{Seat: "billing", AskedAt: seatWaitStart, RemindedAt: hour(2), AnnouncedUntil: hour(3)}
	resumed := SeatWait{Seat: "billing", AskedAt: seatWaitStart, RemindedAt: hour(2), ResumedAt: hour(9)}
	held := reminded
	held.IsOnHold = true
	already := reminded
	already.LeftSeats = []SeatKey{"billing"}
	unplanned := reminded
	unplanned.Seat = "gone"
	for _, tc := range []struct {
		name string
		wait SeatWait
		at   time.Time
		want SeatWaitStep
	}{
		{"before the delay", asked, hour(1.9), SeatWaitNothing},
		{"at the delay", asked, hour(2), SeatWaitRemind},
		{"before the second delay", reminded, hour(3.9), SeatWaitNothing},
		{"at the second delay", reminded, hour(4), SeatWaitMoveUp},
		{"an announced duration replaces the delay", announced, hour(4.9), SeatWaitNothing},
		{"at the end of the announced duration", announced, hour(5), SeatWaitRemind},
		{"a duration announced after the reminder", announcedLate, hour(4.9), SeatWaitNothing},
		{"the delay after that duration", announcedLate, hour(5), SeatWaitMoveUp},
		{"the delay starts again once the owner has answered", resumed, hour(10.9), SeatWaitNothing},
		{"and then it moves up", resumed, hour(11), SeatWaitMoveUp},
		{"on hold", held, hour(40), SeatWaitNothing},
		{"never twice from the same seat", already, hour(40), SeatWaitNothing},
		{"a seat out of the plan", unplanned, hour(40), SeatWaitNothing},
	} {
		if got := waitPlan().NextWaitStep(tc.wait, tc.at); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
	}
}

func TestARequestGoesToTheFirstHeldSeatAbove(t *testing.T) {
	t.Parallel()
	wait := SeatWait{Seat: "billing", AskedAt: seatWaitStart}
	holder, outside := waitSession(10, "billing"), CrewMember{Party: PlanPartyOutside, Lineage: 90}
	for _, tc := range []struct {
		name      string
		situation CrewSituation
		requester CrewMember
		left      []SeatKey
		want      RequestReceiver
	}{
		{"the seat above", waitSituation(holder, waitSession(20, "office"), waitSession(30, "lead")), outside, nil,
			RequestReceiver{CrewMember: waitRequester(20, "office")}},
		{"an empty seat is skipped", waitSituation(holder, waitSession(30, "lead")), outside, nil,
			RequestReceiver{CrewMember: waitRequester(30, "lead")}},
		{"a seat it already left is skipped", waitSituation(holder, waitSession(20, "office"), waitSession(30, "lead")), outside, []SeatKey{"office"},
			RequestReceiver{CrewMember: waitRequester(30, "lead")}},
		{"the owner when nobody is above", waitSituation(holder), outside, nil,
			RequestReceiver{CrewMember: CrewMember{Party: PlanPartyOwner, Account: 1}}},
		{"back to the seat that asked", waitSituation(holder, waitSession(20, "office"), waitSession(21, "office"), waitSession(30, "lead")), waitRequester(21, "office"), nil,
			RequestReceiver{CrewMember: waitRequester(21, "office"), IsRequester: true}},
		{"to a colleague when the one who asked has ended", waitSituation(holder, waitSession(22, "office"), waitSession(30, "lead")), waitRequester(21, "office"), nil,
			RequestReceiver{CrewMember: waitRequester(22, "office"), IsRequester: true}},
		{"back to the top seat that asked, two levels above", waitSituation(holder, waitSession(30, "lead")), waitRequester(30, "lead"), nil,
			RequestReceiver{CrewMember: waitRequester(30, "lead"), IsRequester: true}},
		{"an empty seat that asked is skipped", waitSituation(holder, waitSession(30, "lead")), waitRequester(21, "office"), nil,
			RequestReceiver{CrewMember: waitRequester(30, "lead")}},
		{"back to the owner who asked", waitSituation(holder), CrewMember{Party: PlanPartyOwner, Account: 1}, nil,
			RequestReceiver{CrewMember: CrewMember{Party: PlanPartyOwner, Account: 1}, IsRequester: true}},
	} {
		asked := wait
		asked.LeftSeats = tc.left
		if got := tc.situation.ReceiverAbove(asked, tc.requester, nil); got != tc.want {
			t.Errorf("%s: %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

func TestAnEndedSessionLeavesItsRequestToTheColleagueWithTheFewest(t *testing.T) {
	t.Parallel()
	wait := SeatWait{Seat: "billing", AskedAt: seatWaitStart}
	asleep := waitSession(12, "billing")
	asleep.CanAnswer = false
	crew := waitSituation(waitSession(10, "billing"), waitSession(11, "billing"), asleep, waitSession(13, "billing"), waitSession(20, "office"))
	requester := waitRequester(20, "office")
	for _, tc := range []struct {
		name string
		asks CrewMember
		open map[int64]int
		want int64
	}{
		{"the fewest open requests", requester, map[int64]int{11: 3, 12: 2, 13: 1}, 13},
		{"awake first when they have as many", requester, map[int64]int{11: 2, 12: 0, 13: 0}, 13},
		{"never the one who asked", waitRequester(13, "billing"), map[int64]int{11: 2, 12: 3}, 11},
	} {
		got := crew.ReceiverWhenSessionLeaves(wait, 10, RequestMoveSessionEnded, tc.asks, tc.open)
		if got != (RequestReceiver{CrewMember: waitRequester(tc.want, "billing")}) {
			t.Errorf("%s: %+v, want the session %d", tc.name, got, tc.want)
		}
	}
	alone := waitSituation(waitSession(10, "billing"), waitSession(30, "lead"))
	if got := alone.ReceiverWhenSessionLeaves(wait, 10, RequestMoveSessionEnded, CrewMember{}, nil); got.Seat != "lead" || got.Lineage != 30 {
		t.Errorf("without a colleague: %+v, want the first held seat above", got)
	}
}

func TestAFreedSessionKeepsItsRequestWhenNobodyCanTakeIt(t *testing.T) {
	t.Parallel()
	wait := SeatWait{Seat: "billing", AskedAt: seatWaitStart}
	alone := waitSituation(waitSession(10, "billing"))
	if got := alone.ReceiverWhenSessionLeaves(wait, 10, RequestMoveSeatFreed, CrewMember{}, nil); got != (RequestReceiver{CrewMember: waitRequester(10, "billing")}) {
		t.Errorf("a freed session that still runs: %+v, want it to keep the request", got)
	}
	if got := alone.ReceiverWhenSessionLeaves(wait, 10, RequestMoveSessionEnded, CrewMember{}, nil); got.Party != PlanPartyOwner {
		t.Errorf("an ended session: %+v, want the owner", got)
	}
	led := waitSituation(waitSession(10, "billing"), waitSession(30, "lead"))
	if got := led.ReceiverWhenSessionLeaves(wait, 10, RequestMoveSeatFreed, CrewMember{}, nil); got.Lineage != 30 {
		t.Errorf("a freed session under a held seat: %+v, want the seat above", got)
	}
}

func TestAPassedRequestCountsAgainForWhoeverReceivesIt(t *testing.T) {
	t.Parallel()
	later := seatWaitStart.Add(4 * time.Hour)
	wait := SeatWait{Seat: "billing", AskedAt: seatWaitStart, RemindedAt: seatWaitStart.Add(2 * time.Hour)}
	above := wait.PassedTo(RequestReceiver{CrewMember: waitRequester(20, "office")}, later)
	if above.Seat != "office" || !above.AskedAt.Equal(later) || !above.RemindedAt.IsZero() || above.IsAtRequester || !slices.Equal(above.LeftSeats, []SeatKey{"billing"}) {
		t.Errorf("moved up: %+v", above)
	}
	colleague := wait.PassedTo(RequestReceiver{CrewMember: waitRequester(11, "billing")}, later)
	if colleague.Seat != "billing" || !colleague.AskedAt.Equal(later) || !colleague.RemindedAt.IsZero() || colleague.IsAtRequester || len(colleague.LeftSeats) != 0 {
		t.Errorf("passed to a colleague: %+v", colleague)
	}
}

func TestADurationIsAnnouncedOnceWhoeverHoldsTheRequest(t *testing.T) {
	t.Parallel()
	wait := SeatWait{Seat: "billing", AskedAt: seatWaitStart}
	if refusal := wait.CheckAnnouncement(10); refusal != nil {
		t.Fatalf("the first duration is refused: %+v", refusal)
	}
	wait.HasAnnounced, wait.AnnouncedUntil = true, seatWaitStart.Add(time.Hour)
	for _, receiver := range []CrewMember{waitRequester(11, "billing"), waitRequester(20, "office")} {
		passed := wait.PassedTo(RequestReceiver{CrewMember: receiver}, seatWaitStart)
		if passed.CheckAnnouncement(10) == nil || !passed.AnnouncedUntil.IsZero() {
			t.Errorf("passed to the seat %s, a second duration is allowed: %+v", receiver.Seat, passed)
		}
	}
}

func TestTheSeatThatAskedIsAStepOfTheWayUp(t *testing.T) {
	t.Parallel()
	crew := waitSituation(waitSession(10, "billing"), waitSession(11, "billing"), waitSession(20, "office"), waitSession(30, "lead"))
	requester := waitRequester(20, "office")
	hour := func(hours int) time.Time { return seatWaitStart.Add(time.Duration(hours) * time.Hour) }
	wait := SeatWait{Seat: "billing", AskedAt: seatWaitStart, RemindedAt: hour(2)}
	back := wait.PassedTo(crew.ReceiverAbove(wait, requester, nil), hour(4))
	if back.Seat != "office" || !back.IsAtRequester || !back.RemindedAt.Equal(hour(4)) || crew.Plan.NextWaitStep(back, hour(5)) != SeatWaitNothing {
		t.Fatalf("back to the seat that asked: %+v", back)
	}
	wrote := back
	wrote.ResumedAt = hour(5)
	if got := crew.Plan.NextWaitStep(wrote, hour(6)); got != SeatWaitNothing {
		t.Errorf("it wrote in the thread, and the request does %s", got)
	}
	if got := crew.Plan.NextWaitStep(back, hour(6)); got != SeatWaitMoveUp {
		t.Errorf("it did nothing, and the request does %s", got)
	}
	above := crew.ReceiverAbove(back, requester, nil)
	if want := (RequestReceiver{CrewMember: waitRequester(30, "lead")}); above != want {
		t.Errorf("above the seat that asked: %+v, want %+v", above, want)
	}
	if next := back.PassedTo(above, hour(6)); !slices.Equal(next.LeftSeats, []SeatKey{"billing", "office"}) || next.Seat != "lead" || next.IsAtRequester || !next.RemindedAt.IsZero() {
		t.Errorf("then: %+v", next)
	}
	colleague := crew.ReceiverWhenSessionLeaves(back, 10, RequestMoveSessionEnded, requester, nil)
	if kept := back.PassedTo(colleague, hour(5)); colleague.Lineage != 11 || kept.Seat != "office" || !kept.IsAtRequester || !kept.RemindedAt.Equal(hour(4)) {
		t.Errorf("a colleague takes it over meanwhile: %+v, %+v", colleague, kept)
	}
	crew.Sessions = crew.Sessions[1:]
	again := crew.ReceiverWhenSessionLeaves(back, 11, RequestMoveSessionEnded, requester, nil)
	if kept := back.PassedTo(again, hour(5)); !again.IsRequester || kept.Seat != "office" || !kept.IsAtRequester || slices.Contains(kept.LeftSeats, "office") || !kept.RemindedAt.Equal(hour(5)) {
		t.Errorf("nobody holds it any more: %+v, %+v", again, kept)
	}
	if ownerBack := wait.PassedTo(RequestReceiver{CrewMember: CrewMember{Party: PlanPartyOwner, Account: 1}, IsRequester: true}, hour(4)); ownerBack.IsAtRequester {
		t.Errorf("back at the owner is not waiting at a requester seat: %+v", ownerBack)
	}
}

func TestSeatWaitStepsAreAClosedList(t *testing.T) {
	t.Parallel()
	for _, step := range AllSeatWaitSteps() {
		if !step.Valid() {
			t.Errorf("%q is not valid", step)
		}
	}
	if SeatWaitStep("later").Valid() {
		t.Error("an unknown step is valid")
	}
}
