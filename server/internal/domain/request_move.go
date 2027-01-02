package domain

import "slices"

type RequestMove struct {
	Work    CrewWork
	Request AwaitedRequest
	Open    map[int64]int
	Cause   RequestMoveCause
}

func (move RequestMove) Receiver() RequestReceiver {
	wait, requester := move.Request.waitIn(move.Work.CrewID), move.Request.Requester.memberOf(move.Work.CrewID)
	situation := move.Work.Situation.readableFor(move.Request.Past)
	if move.Cause == RequestMoveUnanswered {
		return situation.ReceiverAbove(wait, requester, move.Open)
	}
	if held := move.Work.Situation.session(move.Request.Holder.Lineage).Seat; held != "" {
		wait.Seat = held
	}
	return situation.ReceiverWhenSessionLeaves(wait, move.Request.Holder.Lineage, move.Cause, requester, move.Open)
}

func (move RequestMove) Without(lineage int64) RequestMove {
	move.Work.Situation.Sessions = slices.DeleteFunc(slices.Clone(move.Work.Situation.Sessions), func(session CrewSession) bool {
		return session.Lineage == lineage
	})
	return move
}

func (move RequestMove) IsKeptByHolder(receiver RequestReceiver) bool {
	return receiver.Lineage != 0 && receiver.Lineage == move.Request.Holder.Lineage
}

func (move RequestMove) CanTell(actor GestureActor) bool {
	return actor.Session != 0 && !actor.IsPerson && !actor.IsGuest && actor.Account == move.Work.Situation.Owner
}

func (move RequestMove) Moved(receiver RequestReceiver, holder string) MovedRequest {
	key := move.Request.Wait.Seat
	if held := move.Request.Holder.memberOf(move.Work.CrewID).Seat; held != "" && move.Cause != RequestMoveUnanswered {
		key = held
	}
	from, _ := move.Work.Situation.Plan.seat(key)
	if move.hasLeftPlan() {
		from = Seat{}
	}
	holders := 0
	for _, session := range move.Work.Situation.Sessions {
		if session.Seat == key {
			holders++
		}
	}
	requester := move.Request.Requester
	return MovedRequest{
		Request: move.Request.Request, From: from, Holders: holders, Cause: move.Cause, Receiver: receiver, Holder: holder,
		IsFromOutside: requester.Account != 0 && requester.Account != move.Work.Situation.Owner,
	}
}

func (move RequestMove) hasLeftPlan() bool {
	_, isPlanned := move.Work.Situation.Plan.seat(move.Request.Wait.Seat)
	return move.Cause == RequestMoveCrewRemoved || move.Cause == RequestMoveSessionEnded && (move.Request.IsStopping || !isPlanned)
}

func (move RequestMove) baseSeat() SeatKey {
	if held := move.Work.Situation.session(move.Request.Holder.Lineage).Seat; held != "" && move.Cause != RequestMoveUnanswered {
		return held
	}
	seat := move.Request.Wait.Seat
	if last := len(move.Request.Wait.LeftSeats) - 1; last >= 0 && move.Request.isAtRequester(move.Work.CrewID) {
		seat = move.Request.Wait.LeftSeats[last]
	}
	return seat
}

func (move RequestMove) waitingSeat() SeatKey {
	if move.hasLeftPlan() {
		return ""
	}
	seat := move.baseSeat()
	if !move.Request.Past.IsBeforeLink {
		return seat
	}
	for _, candidate := range append([]SeatKey{seat}, move.Work.Situation.Plan.seatsAbove(seat)...) {
		if move.Request.Past.MaySeatRead(candidate) {
			return candidate
		}
	}
	return ""
}

func (move RequestMove) closesBecausePastClosed() bool {
	return move.Cause == RequestMoveSessionEnded && move.Request.Past.IsBeforeLink && move.waitingSeat() == ""
}

func (move RequestMove) ClosesUnlessHanded(receiver RequestReceiver) bool {
	return receiver.Party == PlanPartyOwner && (move.hasLeftPlan() || move.closesBecausePastClosed())
}

func (move RequestMove) movesWaitingSeat(receiver RequestReceiver) bool {
	if receiver.Party != PlanPartyOwner || !receiver.IsRequester {
		return false
	}
	seat := move.waitingSeat()
	return seat != "" && seat != move.Request.Wait.Seat
}

func (move RequestMove) Unanswered() RequestUnansweredEvent {
	closed := RequestUnansweredEvent{RequestID: move.Request.Request.MessageID, Cause: RequestUnansweredSeatLeft}
	switch {
	case move.Cause == RequestMoveCrewRemoved:
		closed.Cause = RequestUnansweredCrewRemoved
	case !move.hasLeftPlan() && move.closesBecausePastClosed():
		closed.Cause = RequestUnansweredPastClosed
	}
	return closed
}

func (move RequestMove) WaitWithoutReceiver() SeatWait {
	wait := move.Request.Wait
	wait.LeftSeats = slices.Clone(wait.LeftSeats)
	wait.Seat = move.baseSeat()
	if move.Cause == RequestMoveSessionEnded {
		if approved := move.waitingSeat(); approved != "" {
			wait.Seat = approved
		}
	}
	if !slices.Contains(wait.LeftSeats, wait.Seat) {
		wait.LeftSeats = append(wait.LeftSeats, wait.Seat)
	}
	return wait
}
