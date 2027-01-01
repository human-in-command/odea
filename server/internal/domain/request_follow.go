package domain

import "time"

type RequestFollow struct {
	Step  SeatWaitStep
	Cause RequestMoveCause
}

func (work CrewWork) FollowRequest(request AwaitedRequest, open map[int64]int, now time.Time) RequestFollow {
	if request.IsStopping {
		return RequestFollow{Step: SeatWaitNothing}
	}
	if work.hasLostTheSeat(request) {
		return RequestFollow{Step: SeatWaitForget}
	}
	if work.hasNewHolder(request, open) {
		return RequestFollow{Step: SeatWaitMoveUp, Cause: RequestMoveSeatFreed}
	}
	return RequestFollow{Step: work.Situation.Plan.NextWaitStep(request.waitIn(work.CrewID), now), Cause: RequestMoveUnanswered}
}

func (work CrewWork) hasLostTheSeat(request AwaitedRequest) bool {
	_, isPlanned := work.Situation.Plan.seat(request.Wait.Seat)
	return request.Wait.Seat != "" && !isPlanned && request.Holder.memberOf(work.CrewID).Seat == ""
}

func (work CrewWork) hasNewHolder(request AwaitedRequest, open map[int64]int) bool {
	if request.Wait.Seat == "" || request.Holder.memberOf(work.CrewID).Seat != "" || request.isAtRequester(work.CrewID) {
		return false
	}
	excluded := []int64{request.Holder.Lineage, request.Requester.Lineage}
	return work.Situation.holderWithFewestRequests(request.Wait.Seat, excluded, open) != 0
}
