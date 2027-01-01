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
	if move.Cause == RequestMoveUnanswered {
		return move.Work.Situation.ReceiverAbove(wait, requester, move.Open)
	}
	return move.Work.Situation.ReceiverWhenSessionLeaves(wait, move.Request.Holder.Lineage, move.Cause, requester, move.Open)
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
	holders := 0
	for _, session := range move.Work.Situation.Sessions {
		if session.Seat == key {
			holders++
		}
	}
	return MovedRequest{Request: move.Request.Request, From: from, Holders: holders, Cause: move.Cause, Receiver: receiver, Holder: holder}
}
