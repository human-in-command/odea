package domain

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

func (request AwaitedRequest) waitIn() SeatWait {
	wait, pause := request.Wait, request.HolderPause
	if request.Wait.IsAtRequester {
		pause = request.RequesterPause
	}
	wait.IsOnHold, wait.ResumedAt = pause.IsWaiting, pause.ResumedAt
	return wait
}

func (request AwaitedRequest) ReminderLine() string {
	return RequestFollowupText(request.Request, RequestFollowupReasonHolderAtRest)
}
