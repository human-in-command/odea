package domain

import (
	"slices"
	"time"
)

type RequestFollow struct {
	Step  SeatWaitStep
	Cause RequestMoveCause
}

func (work CrewWork) FollowRequest(request AwaitedRequest, open map[int64]int, now time.Time) RequestFollow {
	if work.IsRemoved {
		if !request.IsHolderGone {
			return RequestFollow{Step: SeatWaitNothing}
		}
		return RequestFollow{Step: SeatWaitMoveUp, Cause: RequestMoveCrewRemoved}
	}
	if request.IsStopping {
		return RequestFollow{Step: SeatWaitNothing}
	}
	_, isPlanned := work.Situation.Plan.seat(request.Wait.Seat)
	if request.IsHolderGone && (!request.Wait.IsAtRequester || !isPlanned) {
		return work.followLeft(request, open)
	}
	if work.hasLostTheSeat(request) {
		return RequestFollow{Step: SeatWaitForget}
	}
	if work.hasNewHolder(request, open) {
		return RequestFollow{Step: SeatWaitMoveUp, Cause: RequestMoveSeatFreed}
	}
	if work.Mode != CrewObserves && work.Situation.IsPaused() {
		return RequestFollow{Step: SeatWaitNothing}
	}
	return RequestFollow{Step: work.Situation.Plan.NextWaitStep(request.waitIn(), now), Cause: RequestMoveUnanswered}
}

func (work CrewWork) followLeft(request AwaitedRequest, open map[int64]int) RequestFollow {
	move := RequestMove{Work: work, Request: request, Open: open, Cause: RequestMoveSessionEnded}
	receiver := move.Receiver()
	isOwnerUntried := receiver.Party == PlanPartyOwner && !receiver.IsRequester && !slices.Contains(request.Wait.LeftSeats, request.Wait.Seat)
	if receiver.Party == PlanPartySeat || move.ClosesUnlessHanded(receiver) || move.movesWaitingSeat(receiver) || isOwnerUntried {
		return RequestFollow{Step: SeatWaitMoveUp, Cause: RequestMoveSessionEnded}
	}
	return RequestFollow{Step: SeatWaitNothing}
}

func (work CrewWork) hasLostTheSeat(request AwaitedRequest) bool {
	_, isPlanned := work.Situation.Plan.seat(request.Wait.Seat)
	return !request.IsHolderGone && request.Wait.Seat != "" && !isPlanned && request.Holder.memberOf(work.CrewID).Seat == ""
}

func (work CrewWork) hasNewHolder(request AwaitedRequest, open map[int64]int) bool {
	if request.Wait.Seat == "" || request.Holder.memberOf(work.CrewID).Seat != "" || request.Wait.IsAtRequester {
		return false
	}
	excluded := []int64{request.Holder.Lineage, request.Requester.Lineage}
	return work.Situation.readableFor(request.Past).holderWithFewestRequests(request.Wait.Seat, excluded, open) != 0
}
