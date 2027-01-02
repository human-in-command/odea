package domain

import (
	"slices"
	"testing"
	"time"
)

func followedRequest(holder, requester int64, seats ...SeatKey) AwaitedRequest {
	actor := func(lineage int64, seat SeatKey) GestureActor {
		return GestureActor{Asked: RecordedActor{Agent: 1, Session: lineage}, Session: lineage, Account: 1, Lineage: lineage, Hold: SeatHold{CrewID: 7, Seat: seat}}
	}
	return AwaitedRequest{StatusID: 5, Wait: SeatWait{Seat: seats[0], AskedAt: seatWaitStart}, Holder: actor(holder, seats[1]), Requester: actor(requester, seats[2])}
}

func TestARequestIsFollowedWithTheDelayOfTheSeatThatHoldsIt(t *testing.T) {
	t.Parallel()
	work := CrewWork{CrewID: 7, Situation: waitSituation(waitSession(10, "billing"), waitSession(20, "office"), waitSession(30, "lead"))}
	late := seatWaitStart.Add(5 * time.Hour)
	held := followedRequest(10, 20, "billing", "billing", "office")
	reminded := held
	reminded.Wait.RemindedAt = seatWaitStart.Add(2 * time.Hour)
	waiting, stopping := reminded, reminded
	waiting.HolderPause.IsWaiting, stopping.IsStopping = true, true
	back := followedRequest(10, 20, "office", "billing", "office")
	back.Wait.RemindedAt, back.Wait.IsAtRequester, back.Wait.LeftSeats = seatWaitStart, true, []SeatKey{"billing"}
	backGonePlanned, backGoneUnplanned := back, back
	backGonePlanned.IsHolderGone, backGonePlanned.Holder.Hold.Seat = true, ""
	backGoneUnplanned.IsHolderGone, backGoneUnplanned.Holder.Hold.Seat, backGoneUnplanned.Wait.Seat = true, "", "gone"
	wrote, holderWaits := back, back
	wrote.RequesterPause.ResumedAt, holderWaits.HolderPause.IsWaiting = seatWaitStart.Add(4*time.Hour), true
	freed := followedRequest(40, 20, "billing", "", "office")
	gone, seated := followedRequest(40, 20, "gone", "", "lead"), followedRequest(10, 20, "gone", "billing", "lead")
	for _, tc := range []struct {
		name    string
		request AwaitedRequest
		want    RequestFollow
	}{
		{"late", held, RequestFollow{SeatWaitRemind, RequestMoveUnanswered}},
		{"reminded, then silent", reminded, RequestFollow{SeatWaitMoveUp, RequestMoveUnanswered}},
		{"its holder waits for the owner", waiting, RequestFollow{SeatWaitNothing, RequestMoveUnanswered}},
		{"its session is being stopped", stopping, RequestFollow{Step: SeatWaitNothing}},
		{"back at the seat that asked, which does nothing", back, RequestFollow{SeatWaitMoveUp, RequestMoveUnanswered}},
		{"back at the seat that asked, holder ended while requester seat stays in plan", backGonePlanned, RequestFollow{SeatWaitMoveUp, RequestMoveUnanswered}},
		{"back at the seat that asked, holder ended after requester seat left plan", backGoneUnplanned, RequestFollow{SeatWaitMoveUp, RequestMoveSessionEnded}},
		{"back at the seat that asked, which wrote", wrote, RequestFollow{SeatWaitNothing, RequestMoveUnanswered}},
		{"only the pause of the awaited seat counts", holderWaits, RequestFollow{SeatWaitMoveUp, RequestMoveUnanswered}},
		{"kept by a freed session, and the seat is taken again", freed, RequestFollow{SeatWaitMoveUp, RequestMoveSeatFreed}},
		{"kept by a freed session, and the seat left the structure", gone, RequestFollow{Step: SeatWaitForget}},
		{"held by a seat, for one that left the structure", seated, RequestFollow{SeatWaitNothing, RequestMoveUnanswered}},
	} {
		if got := work.FollowRequest(tc.request, map[int64]int{}, late); got != tc.want {
			t.Errorf("%s: %+v, want %+v", tc.name, got, tc.want)
		}
	}
	taken := RequestMove{Work: work, Request: freed, Open: map[int64]int{}, Cause: RequestMoveSeatFreed}
	if got := taken.Receiver(); got.Lineage != 10 || got.Seat != "billing" {
		t.Errorf("a seat taken again: %+v, want its new holder", got)
	}
	above := RequestMove{Work: work, Request: back, Open: map[int64]int{}, Cause: RequestMoveUnanswered}
	if got := above.Receiver(); got.Lineage != 30 {
		t.Errorf("above the seat that asked: %+v, want the lead", got)
	}
}

func TestSessionsThatLeaveTogetherDoNotPassTheirRequestsToEachOther(t *testing.T) {
	t.Parallel()
	work := CrewWork{CrewID: 7, Situation: waitSituation(waitSession(10, "billing"), waitSession(11, "billing"), waitSession(30, "lead"))}
	requests := []AwaitedRequest{followedRequest(10, 0, "billing", "billing", ""), followedRequest(30, 0, "lead", "lead", "")}
	leave := SeatLeave{CrewID: 7, Lineages: []int64{10, 11}, Cause: RequestMoveSessionEnded}
	moves := leave.Moves(work, requests)
	if len(moves) != 1 || moves[0].Receiver().Lineage != 30 {
		t.Fatalf("moves = %+v, want one request, for the lead", moves)
	}
	if next := moves[0].Without(30).Receiver(); next.Party != PlanPartyOwner {
		t.Errorf("when the lead cannot take it: %+v, want the owner", next)
	}
	if !leave.HasRequests(requests) || leave.HasRequests(requests[1:]) {
		t.Error("only the requests of the sessions that leave count")
	}
	if moved := moves[0].Moved(moves[0].Receiver(), "holder"); moved.From.Key != "billing" || moved.Cause != RequestMoveSessionEnded {
		t.Errorf("moved = %+v, want it from the billing seat", moved)
	}
}

func TestAFreedSeatPassesOnlyTheRequestsOfItsCrew(t *testing.T) {
	t.Parallel()
	work := CrewWork{CrewID: 7, Situation: waitSituation(waitSession(10, "billing"), waitSession(11, "billing"))}
	inside, outside, colleague := followedRequest(10, 0, "billing", "billing", ""), followedRequest(10, 0, "billing", "billing", ""), followedRequest(11, 0, "billing", "billing", "")
	inside.Request.ThreadID, outside.Request.ThreadID, colleague.Request.ThreadID = 1, 2, 2
	outside.StatusID, colleague.StatusID = 6, 8
	requests := []AwaitedRequest{inside, outside, colleague}
	freed := SeatLeave{CrewID: 7, Lineages: []int64{10}, Cause: RequestMoveSeatFreed, Threads: []int64{1}}
	if moves := freed.Moves(work, requests); len(moves) != 1 || moves[0].Request.StatusID != 5 || moves[0].Receiver().Lineage != 11 {
		t.Errorf("moves = %+v, want the request of the crew, for the colleague", moves)
	}
	if left := freed.NoLongerAwaited(requests); !slices.Equal(left, []int64{6}) {
		t.Errorf("no longer awaited = %v, want the one outside the crew", left)
	}
	if freed.HasRequests(requests[1:]) {
		t.Error("a request outside the crew counts for the freed seat")
	}
	freed.Threads = nil
	if moves := freed.Moves(work, requests); len(moves) != 0 {
		t.Errorf("without a thread of the crew, moves = %+v", moves)
	}
	ended := SeatLeave{CrewID: 7, Lineages: []int64{10}, Cause: RequestMoveSessionEnded}
	if moves, left := ended.Moves(work, requests), ended.NoLongerAwaited(requests); len(moves) != 2 || left != nil {
		t.Errorf("an ended session: %d moves, %v no longer awaited, want everything passed", len(moves), left)
	}
}
