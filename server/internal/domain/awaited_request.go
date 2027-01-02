package domain

import "slices"

type AwaitedRequest struct {
	StatusID       int64
	Request        RequestFollowupRequest
	Wait           SeatWait
	Holder         GestureActor
	HolderPause    OwnerPause
	Requester      GestureActor
	RequesterPause OwnerPause
	Past           PastRequestAccess
	IsStopping     bool
	IsHolderGone   bool
}

func OpenRequestsByLineage(requests []AwaitedRequest) map[int64]int {
	open := map[int64]int{}
	for _, request := range requests {
		open[request.Holder.Lineage]++
	}
	return open
}

func (request AwaitedRequest) isAtRequester(crewID int64) bool {
	asked := request.Requester.memberOf(crewID).Seat
	return asked != "" && request.Wait.Seat == asked && request.Holder.memberOf(crewID).Seat != asked &&
		len(request.Wait.LeftSeats) > 0 && !slices.Contains(request.Wait.LeftSeats, asked)
}

func (request AwaitedRequest) waitIn(crewID int64) SeatWait {
	wait, pause := request.Wait, request.HolderPause
	if request.isAtRequester(crewID) {
		pause = request.RequesterPause
	}
	wait.IsOnHold, wait.ResumedAt = pause.IsWaiting, pause.ResumedAt
	return wait
}

func (request AwaitedRequest) ReminderLine() string {
	return RequestFollowupText(request.Request, RequestFollowupReasonHolderAtRest)
}
