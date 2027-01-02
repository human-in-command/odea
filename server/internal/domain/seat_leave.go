package domain

import "slices"

type SeatLeave struct {
	CrewID   int64
	Lineages []int64
	Cause    RequestMoveCause
}

func (leave SeatLeave) HasRequests(requests []AwaitedRequest) bool {
	return slices.ContainsFunc(requests, func(request AwaitedRequest) bool { return slices.Contains(leave.Lineages, request.Holder.Lineage) })
}

func (leave SeatLeave) Moves(work CrewWork, requests []AwaitedRequest) []RequestMove {
	open := OpenRequestsByLineage(requests)
	var moves []RequestMove
	for _, request := range requests {
		if !slices.Contains(leave.Lineages, request.Holder.Lineage) {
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
