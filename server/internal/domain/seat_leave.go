package domain

import "slices"

type SeatLeave struct {
	CrewID   int64
	Lineages []int64
	Cause    RequestMoveCause
	Threads  []int64
}

func (leave SeatLeave) passesOn(request AwaitedRequest) bool {
	return slices.Contains(leave.Lineages, request.Holder.Lineage) &&
		(leave.Cause != RequestMoveSeatFreed || slices.Contains(leave.Threads, request.Request.ThreadID))
}

func (leave SeatLeave) HasRequests(requests []AwaitedRequest) bool {
	return slices.ContainsFunc(requests, leave.passesOn)
}

func (leave SeatLeave) NoLongerAwaited(requests []AwaitedRequest) []int64 {
	var statuses []int64
	for _, request := range requests {
		if slices.Contains(leave.Lineages, request.Holder.Lineage) && !leave.passesOn(request) {
			statuses = append(statuses, request.StatusID)
		}
	}
	return statuses
}

func (leave SeatLeave) Moves(work CrewWork, requests []AwaitedRequest) []RequestMove {
	open := OpenRequestsByLineage(requests)
	var moves []RequestMove
	for _, request := range requests {
		if !leave.passesOn(request) {
			continue
		}
		move := RequestMove{Work: work, Request: request, Open: open, Cause: leave.Cause}
		for _, lineage := range leave.Lineages {
			if lineage != request.Holder.Lineage {
				move = move.Without(lineage)
			}
		}
		moves = append(moves, move)
	}
	return moves
}
