package domain

import (
	"cmp"
	"slices"
	"time"
)

type SeatReceiverCandidate struct {
	Lineage      int64
	OpenRequests int
	StartedAt    time.Time
}

func ChooseSeatReceiver(candidates []SeatReceiverCandidate) (int64, bool) {
	if len(candidates) == 0 {
		return 0, false
	}
	ranked := slices.Clone(candidates)
	slices.SortFunc(ranked, func(left, right SeatReceiverCandidate) int {
		return cmp.Or(
			cmp.Compare(left.OpenRequests, right.OpenRequests),
			left.StartedAt.Compare(right.StartedAt),
			cmp.Compare(left.Lineage, right.Lineage),
		)
	})
	return ranked[0].Lineage, true
}

// SeatReceiverHold is one session holding a seat of a crew, with what ChooseSeatReceiver counts.
type SeatReceiverHold struct {
	Seat      SeatKey
	Candidate SeatReceiverCandidate
}

// ChooseSeatReceiverFor picks the session that receives a write to an open seat. A seat
// with no holder passes the write up to the first seat held above it.
func ChooseSeatReceiverFor(plan StructurePlan, open SeatKey, holds []SeatReceiverHold) (int64, bool) {
	for key, steps := open, 0; key != "" && steps <= len(plan.Seats); steps++ {
		var candidates []SeatReceiverCandidate
		for _, hold := range holds {
			if hold.Seat == key {
				candidates = append(candidates, hold.Candidate)
			}
		}
		if lineage, ok := ChooseSeatReceiver(candidates); ok {
			return lineage, true
		}
		seat, known := plan.seat(key)
		if !known {
			return 0, false
		}
		key = seat.Above
	}
	return 0, false
}
