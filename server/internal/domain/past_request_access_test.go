package domain

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestAPastRequestSkipsUnapprovedSeatsWithoutDelay(t *testing.T) {
	t.Parallel()
	work := CrewWork{CrewID: 7, Situation: waitSituation(waitSession(10, "billing"), waitSession(20, "office"), waitSession(30, "lead"))}
	agent := GestureActor{Asked: RecordedActor{Agent: 3, Session: 90}, Session: 90, Account: 1, Lineage: 90}

	request := followedRequest(10, 90, "billing", "billing", "")
	request.Requester = agent
	request.Past = PastRequestAccess{IsBeforeLink: true, ApprovedSeats: []SeatKey{"lead"}}

	unanswered := RequestMove{Work: work, Request: request, Open: map[int64]int{}, Cause: RequestMoveUnanswered}
	if got := unanswered.Receiver(); got.Seat != "lead" || got.Lineage != 30 {
		t.Errorf("unanswered: %+v, want lead skipping unapproved office", got)
	}

	ended := RequestMove{Work: work, Request: request, Open: map[int64]int{}, Cause: RequestMoveSessionEnded}
	if got := ended.Receiver(); got.Seat != "lead" || got.Lineage != 30 {
		t.Errorf("session ended: %+v, want lead skipping unapproved office", got)
	}

	withReader := request
	withReader.Past.ReaderLineages = []int64{20}
	if got := (RequestMove{Work: work, Request: withReader, Open: map[int64]int{}, Cause: RequestMoveUnanswered}).Receiver(); got.Seat != "office" || got.Lineage != 20 {
		t.Errorf("session already reading the thread: %+v, want office", got)
	}

	noApproved := request
	noApproved.Past = PastRequestAccess{IsBeforeLink: true}
	for _, cause := range []RequestMoveCause{RequestMoveUnanswered, RequestMoveSessionEnded} {
		move := RequestMove{Work: work, Request: noApproved, Open: map[int64]int{}, Cause: cause}
		if got := move.Receiver(); got.Party != PlanPartyOwner || got.IsRequester {
			t.Errorf("agent request without approved seat (%s): %+v, want owner", cause, got)
		}
	}
}

func TestAPastRequestOfTheOwnerWaitsAtTheApprovedSeat(t *testing.T) {
	t.Parallel()
	owner := GestureActor{Asked: RecordedActor{Agent: 2}, Account: 1, IsPerson: true}
	request := followedRequest(10, 0, "billing", "billing", "")
	request.Requester = owner
	request.Past = PastRequestAccess{IsBeforeLink: true, ApprovedSeats: []SeatKey{"lead"}}

	work := CrewWork{CrewID: 7, Situation: waitSituation(waitSession(10, "billing"), waitSession(20, "office"))}
	move := RequestMove{Work: work, Request: request, Open: map[int64]int{}, Cause: RequestMoveSessionEnded}
	receiver := move.Receiver()
	if receiver.Party != PlanPartyOwner || !receiver.IsRequester {
		t.Fatalf("receiver = %+v, want owner requester", receiver)
	}
	if move.ClosesUnlessHanded(receiver) {
		t.Fatal("lead is approved above: the request must wait, not close")
	}
	kept := move.WaitWithoutReceiver()
	if kept.Seat != "lead" || !slices.Equal(kept.LeftSeats, []SeatKey{"lead"}) {
		t.Fatalf("waiting seat = %+v, want lead", kept)
	}

	waiting := request
	waiting.IsHolderGone, waiting.Holder.Hold.Seat, waiting.Wait = true, "", kept
	emptyLead := CrewWork{CrewID: 7, Situation: waitSituation(waitSession(11, "billing"), waitSession(20, "office"))}
	if got := emptyLead.FollowRequest(waiting, map[int64]int{}, seatWaitStart.Add(50*time.Hour)); got != (RequestFollow{Step: SeatWaitNothing}) {
		t.Errorf("unapproved seats held while lead is empty: %+v, want nothing", got)
	}

	takenLead := CrewWork{CrewID: 7, Situation: waitSituation(waitSession(20, "office"), waitSession(30, "lead"))}
	if got := takenLead.FollowRequest(waiting, map[int64]int{}, seatWaitStart); got != (RequestFollow{Step: SeatWaitMoveUp, Cause: RequestMoveSessionEnded}) {
		t.Errorf("session placed on approved seat: %+v, want move up", got)
	}
	if got := (RequestMove{Work: takenLead, Request: waiting, Open: map[int64]int{}, Cause: RequestMoveSessionEnded}).Receiver(); got.Seat != "lead" || got.Lineage != 30 {
		t.Errorf("receiver once lead is held = %+v, want lead", got)
	}

	freedThenEnded := request
	freedThenEnded.IsHolderGone, freedThenEnded.Holder.Hold.Seat = true, ""
	if got := emptyLead.FollowRequest(freedThenEnded, map[int64]int{}, seatWaitStart); got != (RequestFollow{Step: SeatWaitMoveUp, Cause: RequestMoveSessionEnded}) {
		t.Errorf("freed session ended while seat_waits still names billing: %+v, want update to lead", got)
	}

	freedAlive := request
	freedAlive.Holder.Hold.Seat = ""
	if got := emptyLead.FollowRequest(freedAlive, map[int64]int{}, seatWaitStart); got.Cause == RequestMoveSeatFreed {
		t.Errorf("unapproved colleague on billing must not take freed past request: %+v", got)
	}

	facts := attentionFacts()
	gone := ago(time.Hour)
	facts.Holds = []SeatHold{{Seat: "lead", EndedAt: &gone}, {Seat: "billing", EndedAt: &gone}}
	facts.Plan.Seats[0].SessionsEnd, facts.Plan.Seats[1].SessionsEnd = SeatSessionEndsWhenDelivered, SeatSessionEndsWhenDelivered
	facts.LeftRequests = []AttentionRequest{{MessageID: 10, Seat: kept.Seat, At: ago(2 * time.Hour)}}
	found := facts.Attention(attentionNow)
	if len(found) != 1 || found[0].Kind != AttentionSeatEmpty || found[0].Seat != "lead" {
		t.Errorf("attention = %+v, want empty lead seat", found)
	}
}

func TestAPastRequestOfTheOwnerClosesWhenNoSeatIsApproved(t *testing.T) {
	t.Parallel()
	owner := GestureActor{Asked: RecordedActor{Agent: 2}, Account: 1, IsPerson: true}
	request := followedRequest(10, 0, "billing", "billing", "")
	request.Request.MessageID = 12
	request.Requester = owner
	request.Past = PastRequestAccess{IsBeforeLink: true}

	work := CrewWork{CrewID: 7, Situation: waitSituation(waitSession(10, "billing"), waitSession(20, "office"), waitSession(30, "lead"))}

	alive := RequestMove{Work: work, Request: request, Open: map[int64]int{}, Cause: RequestMoveUnanswered}
	if alive.ClosesUnlessHanded(alive.Receiver()) {
		t.Error("an alive holder keeps its request when unanswered")
	}

	ended := RequestMove{Work: work, Request: request, Open: map[int64]int{}, Cause: RequestMoveSessionEnded}
	receiver := ended.Receiver()
	if receiver.Party != PlanPartyOwner || !receiver.IsRequester || !ended.ClosesUnlessHanded(receiver) {
		t.Fatalf("ended = %+v, closes=%v, want closed at owner", receiver, ended.ClosesUnlessHanded(receiver))
	}
	closed := ended.Unanswered()
	if closed.Cause != RequestUnansweredPastClosed || closed.Required() != nil {
		t.Fatalf("unanswered = %+v (%v)", closed, closed.Required())
	}
	want := "Request #12 is closed without an answer: no seat that could take it over may read the past of this thread. Ask again, and the new request goes to the crew."
	if got := closed.Line(); got != want {
		t.Errorf("line = %q, want %q", got, want)
	}
	if !strings.Contains(closed.LineToRequester(), "no seat that could take it over may read the past of this thread.") {
		t.Errorf("line to requester = %q", closed.LineToRequester())
	}

	unlinked := request
	unlinked.IsHolderGone, unlinked.Holder.Hold.Seat, unlinked.Wait.Seat = true, "", "lead"
	if got := work.FollowRequest(unlinked, map[int64]int{}, seatWaitStart); got != (RequestFollow{Step: SeatWaitMoveUp, Cause: RequestMoveSessionEnded}) {
		t.Errorf("waiting request after approval removed: %+v, want close on follow", got)
	}
}
